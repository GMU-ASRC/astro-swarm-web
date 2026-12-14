package bench

import (
	"math"

	"astroswarm/worker/internal/blocks"
	"astroswarm/worker/internal/godot"
	"astroswarm/worker/internal/sim"
)

// Levels 3 to 5 all pit one scattered line against a stream of evaders. Group
// waves send one evader per defender at once, a fixed number of times; waves
// send them one at a time for as long as the line lasts; a siege sends the
// whole group at once off the arena edges.
const (
	AssaultModeGroupWaves = "group_waves"
	AssaultModeWaves      = "waves"
	AssaultModeSiege      = "siege"
	AssaultModeStream     = "stream"

	GroupWaveCount = 2

	WaveGapFrames      = 90      // frames between one evader resolving and the next wave launching
	WaveSpawnSeedShift = 4400000 // rng seed offset for the spawn bearings of a run
	WaveConsecutiveMax = 3       // count of consecutive clean defender counts that ends the sweep

	StreamEvaders            = 10
	StreamIntervalFrames     = 180
	StreamEvadersPerDefender = 2
	StreamBaseDefenders      = 5
	StreamLevel2DelayFrames  = 600
	StreamSpawnRadius        = 1000.0
	SpawnClearance           = 150.0

	SiegeEvaders     = 5    // count, evaders that arrive together in a siege
	SiegeEdgeInset   = 60.0 // pixels the siege spawn band sits inside the arena border
	SiegeAngleJitter = 0.35 // radians a siege spawn bearing may wander inside its slice
	SiegeWaveMax     = 5

	AttritionEvaderSpeedBonus = 1.0
	MinEvaderSpeedMeters      = 2.0

	AssaultTailFrames   = 180 // frames recorded after the last evader of a siege is resolved
	AssaultRecordStride = 3   // physics frames per recorded frame, so a long run stays replayable

	// An assault match runs a whole stream of evaders, so the level 1 and 2 sweep
	// budget would put a job into the tens of thousands of matches. These mirror
	// the server's own assault budget and are what a run falls back on when the
	// server does not report one.
	DefaultAssaultSweepMax    = 40 // count, largest defender count in an assault ring sweep
	DefaultStreamSweepMax     = 100
	DefaultAssaultSweepTrials = 20 // count, trials per defender count in an assault ring sweep
)

type AssaultInput struct {
	Algorithm       []blocks.Script
	GenomeStages    []GenomeStage
	Placements      []Placement
	Rules           AssaultRules
	Seed            int64
	MatchFrames     int
	SinglePrecision bool
	Record          bool
}

type AssaultRules struct {
	Arena             Arena
	Mode              string
	DestroysDefenders bool
	StartDelayFrames  int
	VanishOnDetect    bool
	TrackCircliness   bool
	StreamScales      bool
	EvaderSpeedBonus  float64
}

func RulesFor(levelID string) AssaultRules {
	number := LevelNumber(levelID)
	rules := AssaultRules{Arena: ArenaFor(levelID), Mode: AssaultMode(levelID), DestroysDefenders: IsAttritionLevel(levelID)}
	if number == 4 {
		rules.EvaderSpeedBonus = AttritionEvaderSpeedBonus * blocks.PixelsPerMeter
	}
	if rules.Mode == AssaultModeStream {
		rules.TrackCircliness = true
		rules.VanishOnDetect = number == 1
		if number == 2 {
			rules.StartDelayFrames = StreamLevel2DelayFrames
			rules.StreamScales = true
		}
	}
	return rules
}

// One launched evader, tagged with how many defenders were still standing when
// it left the ring. That is what turns a run into a risk-against-line-size
// curve once every trial is pooled.
type AttritionSample struct {
	Defenders int // line size when this evader launched
	Remaining int // line size once it was resolved, after any trade
	Destroyed bool
}

type AssaultOutput struct {
	Outcome       string
	Mode          string
	Defenders     int
	Launched      int
	Resolved      int
	Destroyed     int
	Breaches      int
	DefendersLost int
	Detected      int
	Circliness    float64
	DetectionTime float64
	CaptureTime   float64
	GoalTime      float64
	EndTime       float64
	Samples       []AttritionSample
	Frames        [][]int
	FramesPacked  string
	ViewDistance  float64
	FovDegrees    float64
	Speed         float64
	HullRadius    float64

	GenomeSwitches     int
	GenomeSwitchFrames []int
}

type assaultDefender struct {
	ship  *sim.Ship
	alive bool
}

type assaultEvader struct {
	ship     *sim.Ship
	slot     int
	breached bool
	detected bool
	atLaunch int
}

func RunAssaultMatch(input AssaultInput) AssaultOutput {
	config := blocks.ConfigFromScripts(input.Algorithm, defaultShipConfig())

	arena := input.Rules.Arena
	siege := input.Rules.Mode == AssaultModeSiege
	stream := input.Rules.Mode == AssaultModeStream
	groupWaves := input.Rules.Mode == AssaultModeGroupWaves
	groupWaveSize := max(1, len(input.Placements))
	groupWavesLaunched := 0
	siegeWavesLaunched := 0
	streamTotal, streamInterval := streamPlan(input.Rules, len(input.Placements))
	world := sim.NewWorld(godot.NewRNGFromInt(input.Seed), input.SinglePrecision)
	spawnRNG := godot.NewRNGFromInt(input.Seed + WaveSpawnSeedShift)

	output := AssaultOutput{
		Mode:          input.Rules.Mode,
		Circliness:    -1.0,
		Defenders:     len(input.Placements),
		DetectionTime: -1.0,
		CaptureTime:   -1.0,
		GoalTime:      -1.0,
		EndTime:       -1.0,
		ViewDistance:  config.ViewDistance,
		FovDegrees:    config.FovDegrees,
		Speed:         config.Speed,
		HullRadius:    config.HullRadius,
	}

	defenders := make([]*assaultDefender, 0, len(input.Placements))
	live := make([]*sim.Ship, 0, len(input.Placements))
	for _, placement := range input.Placements {
		ship := sim.NewShip(sim.TeamDefender, input.Algorithm)
		ship.ArenaSize = arena.Size
		ship.CollisionsEnabled = false
		ship.ApplyConfig(config)
		ship.Position = placement.Position
		ship.Rotation = placement.Rotation
		world.Add(ship)
		defenders = append(defenders, &assaultDefender{ship: ship, alive: true})
		live = append(live, ship)
	}

	slots := 1
	if siege {
		slots = SiegeEvaders
	} else if stream {
		slots = streamTotal
	} else if groupWaves {
		slots = groupWaveSize
	}
	inFlight := make([]*assaultEvader, slots)

	launch := func(spawn godot.Vec) {
		slot := freeSlot(inFlight)
		if slot < 0 {
			return
		}
		ship := sim.NewShip(sim.TeamEvader, enemyProgram)
		ship.ArenaSize = arena.Size
		ship.SpeedMult = evaderSpeedMult(live, config.Speed, input.Rules.EvaderSpeedBonus)
		ship.CollisionsEnabled = false
		ship.IsEvader = true
		ship.Position = spawn
		ship.Rotation = arena.Center.Sub(spawn).Angle()
		world.Add(ship)
		inFlight[slot] = &assaultEvader{ship: ship, slot: slot, atLaunch: len(live)}
		output.Launched++
	}

	launchSiegeWave := func() {
		base := spawnRNG.Randf() * godot.Tau
		for index := 0; index < SiegeEvaders; index++ {
			slice := godot.Tau * float64(index) / float64(SiegeEvaders)
			angle := base + slice + spawnRNG.RandfRange(-SiegeAngleJitter, SiegeAngleJitter)
			launch(SiegeEdgePoint(arena, angle))
		}
		siegeWavesLaunched++
	}

	if siege {
		launchSiegeWave()
	}

	launchGroupWave := func() {
		base := spawnRNG.Randf() * godot.Tau
		for index := 0; index < groupWaveSize; index++ {
			slice := godot.Tau * float64(index) / float64(groupWaveSize)
			angle := base + slice + spawnRNG.RandfRange(-SiegeAngleJitter, SiegeAngleJitter)
			launch(spawnBeyondLine(arena, angle, EnemySpawnRadius, live))
		}
		groupWavesLaunched++
	}

	if groupWaves {
		launchGroupWave()
	} else if !siege && !stream {
		launch(waveSpawn(spawnRNG, arena, live))
	}

	streamTimer := input.Rules.StartDelayFrames
	if stream && streamTimer <= 0 {
		launch(streamSpawn(spawnRNG, arena, live))
		streamTimer = streamInterval
	}
	circliness := CirclinessTracker{}
	genomes := newGenomeSwitcher(input.GenomeStages, len(live))

	delta := 1.0 / float64(PhysicsTicksPerSecond)
	gap := WaveGapFrames
	endFrame := -1
	frame := 0

	for frame < input.MatchFrames {
		frame++
		if input.Record && frame%AssaultRecordStride == 0 {
			output.Frames = append(output.Frames, assaultSnapshot(defenders, inFlight))
		}

		for _, entry := range inFlight {
			if entry == nil {
				continue
			}
			if !entry.detected && anyDefenderSees(live, entry.ship) {
				entry.detected = true
				output.Detected++
				if output.DetectionTime < 0.0 {
					output.DetectionTime = frameToTime(frame)
				}
				if input.Rules.VanishOnDetect {
					output.Destroyed++
					output.Resolved++
					output.Samples = append(output.Samples, AttritionSample{Defenders: entry.atLaunch, Remaining: len(live), Destroyed: true})
					world.Remove(entry.ship)
					inFlight[entry.slot] = nil
					continue
				}
			}
			if !entry.breached && entry.ship.Position.DistanceTo(arena.Center) <= PlanetRadius+GoalMargin {
				if output.GoalTime < 0.0 {
					output.GoalTime = frameToTime(frame)
				}
				entry.breached = true
				output.Breaches++
				output.Resolved++
				output.Samples = append(output.Samples, AttritionSample{Defenders: entry.atLaunch, Remaining: len(live)})
				world.Remove(entry.ship)
				inFlight[entry.slot] = nil
				continue
			}
			if input.Rules.VanishOnDetect {
				continue
			}
			catcher := defenderTouching(live, entry.ship)
			if catcher == nil {
				continue
			}
			if output.CaptureTime < 0.0 {
				output.CaptureTime = frameToTime(frame)
			}
			output.Destroyed++
			output.Resolved++
			world.Remove(entry.ship)
			inFlight[entry.slot] = nil
			if input.Rules.DestroysDefenders {
				live = removeShip(live, catcher)
				world.Remove(catcher)
				killDefender(defenders, catcher)
				output.DefendersLost++
				genomes.update(live, len(output.Frames))
				matchEvaderSpeeds(inFlight, live, config.Speed, input.Rules.EvaderSpeedBonus)
			}
			output.Samples = append(output.Samples, AttritionSample{Defenders: entry.atLaunch, Remaining: len(live), Destroyed: true})
		}

		if input.Rules.TrackCircliness && frame%CirclinessSampleStride == 0 {
			circliness.Sample(live)
		}

		if !siege && len(live) < 1 {
			break
		}

		if stream {
			if output.Launched < streamTotal {
				streamTimer--
				if streamTimer <= 0 {
					launch(streamSpawn(spawnRNG, arena, live))
					streamTimer = streamInterval
				}
			} else if allSlotsFree(inFlight) {
				if endFrame < 0 {
					endFrame = frame + AssaultTailFrames
				}
				if frame >= endFrame {
					break
				}
			}
		} else if siege {
			if !allSlotsFree(inFlight) {
				gap = WaveGapFrames
			} else if siegeWavesLaunched < SiegeWaveMax && len(live) > 0 {
				gap--
				if gap <= 0 {
					gap = WaveGapFrames
					launchSiegeWave()
				}
			} else {
				if endFrame < 0 {
					endFrame = frame + AssaultTailFrames
				}
				if frame >= endFrame {
					break
				}
			}
		} else if groupWaves {
			if !allSlotsFree(inFlight) {
				gap = WaveGapFrames
			} else if groupWavesLaunched < GroupWaveCount {
				gap--
				if gap <= 0 {
					gap = WaveGapFrames
					launchGroupWave()
				}
			} else {
				if endFrame < 0 {
					endFrame = frame + AssaultTailFrames
				}
				if frame >= endFrame {
					break
				}
			}
		} else if freeSlot(inFlight) < 0 {
			gap = WaveGapFrames
		} else {
			gap--
			if gap <= 0 {
				gap = WaveGapFrames
				launch(waveSpawn(spawnRNG, arena, live))
			}
		}

		world.Step(delta)
	}

	output.EndTime = frameToTime(frame)
	output.GenomeSwitches = genomes.switches
	output.GenomeSwitchFrames = genomes.frames
	output.Circliness = circliness.Average()
	output.Outcome = classifyAssault(output, siege, stream, streamTotal, groupWaves && groupWavesLaunched < GroupWaveCount)
	return output
}

// A run is clean only if nothing touched the planet. A siege or group wave run
// that ran out of clock with evaders still inbound decided nothing, so it times
// out instead.
func classifyAssault(output AssaultOutput, siege bool, stream bool, streamTotal int, wavesUnsent bool) string {
	if output.Breaches > 0 {
		return OutcomeLose
	}
	if wavesUnsent {
		return OutcomeTimeout
	}
	if (siege || output.Mode == AssaultModeGroupWaves) && output.Resolved < output.Launched {
		return OutcomeTimeout
	}
	if stream && (output.Launched < streamTotal || output.Resolved < output.Launched) {
		return OutcomeTimeout
	}
	return OutcomeWin
}

func streamPlan(rules AssaultRules, defenders int) (int, int) {
	if !rules.StreamScales || defenders < 1 {
		return StreamEvaders, StreamIntervalFrames
	}
	total := StreamEvadersPerDefender * defenders
	interval := max(1, int(math.Round(float64(StreamIntervalFrames*StreamBaseDefenders)/float64(defenders))))
	return total, interval
}

func streamSpawn(rng *godot.RNG, arena Arena, defenders []*sim.Ship) godot.Vec {
	return spawnBeyondLine(arena, rng.Randf()*godot.Tau, StreamSpawnRadius, defenders)
}

func waveSpawn(rng *godot.RNG, arena Arena, defenders []*sim.Ship) godot.Vec {
	return spawnBeyondLine(arena, rng.Randf()*godot.Tau, EnemySpawnRadius, defenders)
}

func spawnBeyondLine(arena Arena, angle float64, baseRadius float64, defenders []*sim.Ship) godot.Vec {
	distance := math.Max(baseRadius, farthestDefenderDistance(arena, defenders)+SpawnClearance)
	edgeDistance := SiegeEdgePoint(arena, angle).DistanceTo(arena.Center)
	return arena.Center.Add(godot.Vec{X: math.Min(distance, edgeDistance)}.Rotated(angle))
}

func farthestDefenderDistance(arena Arena, defenders []*sim.Ship) float64 {
	farthest := 0.0
	for _, defender := range defenders {
		farthest = math.Max(farthest, defender.Position.DistanceTo(arena.Center))
	}
	return farthest
}

// Walks out from the planet on a bearing until it meets the arena border, so a
// siege spawn lands on the edge of the screen rather than on a ring.
func SiegeEdgePoint(arena Arena, angle float64) godot.Vec {
	direction := godot.Vec{X: 1.0}.Rotated(angle)
	halfWidth := arena.Size.X*0.5 - SiegeEdgeInset
	halfHeight := arena.Size.Y*0.5 - SiegeEdgeInset
	reach := math.Inf(1)
	if math.Abs(direction.X) > 0.0001 {
		reach = math.Min(reach, halfWidth/math.Abs(direction.X))
	}
	if math.Abs(direction.Y) > 0.0001 {
		reach = math.Min(reach, halfHeight/math.Abs(direction.Y))
	}
	return arena.Center.Add(direction.Scale(reach))
}

func allSlotsFree(inFlight []*assaultEvader) bool {
	for _, entry := range inFlight {
		if entry != nil {
			return false
		}
	}
	return true
}

func freeSlot(inFlight []*assaultEvader) int {
	for index, entry := range inFlight {
		if entry == nil {
			return index
		}
	}
	return -1
}

func killDefender(defenders []*assaultDefender, target *sim.Ship) {
	for _, entry := range defenders {
		if entry.ship == target {
			entry.alive = false
			return
		}
	}
}

func defenderTouching(defenders []*sim.Ship, evader *sim.Ship) *sim.Ship {
	for _, defender := range defenders {
		if defender.Touches(evader) {
			return defender
		}
	}
	return nil
}

func removeShip(ships []*sim.Ship, target *sim.Ship) []*sim.Ship {
	out := ships[:0]
	for _, ship := range ships {
		if ship != target {
			out = append(out, ship)
		}
	}
	return out
}

// Every frame carries the same slots in the same order, dead ships included as
// -1, so the delta packing and the player never have to guess what moved.
func assaultSnapshot(defenders []*assaultDefender, inFlight []*assaultEvader) []int {
	frame := make([]int, 0, (len(defenders)+len(inFlight))*3)
	for _, entry := range defenders {
		if !entry.alive {
			frame = append(frame, -1, -1, 0)
			continue
		}
		frame = append(frame, int(entry.ship.Position.X), int(entry.ship.Position.Y), int(godot.RadToDeg(entry.ship.Rotation)))
	}
	for _, entry := range inFlight {
		if entry == nil {
			frame = append(frame, -1, -1, 0)
			continue
		}
		frame = append(frame, int(entry.ship.Position.X), int(entry.ship.Position.Y), int(godot.RadToDeg(entry.ship.Rotation)))
	}
	return frame
}
