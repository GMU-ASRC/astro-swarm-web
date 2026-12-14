package bench

import (
	"math"

	"astroswarm/worker/internal/blocks"
	"astroswarm/worker/internal/sim"
)

func evaderSpeedMult(defenders []*sim.Ship, fallbackSpeed float64, speedBonus float64) float64 {
	speed := fallbackSpeed
	if len(defenders) > 0 {
		speed = defenders[0].MaxSpeed
	}
	minimumSpeed := MinEvaderSpeedMeters * blocks.PixelsPerMeter
	return math.Max(speed+speedBonus, minimumSpeed) / sim.DefaultSpeed
}

func matchEvaderSpeeds(inFlight []*assaultEvader, defenders []*sim.Ship, fallbackSpeed float64, speedBonus float64) {
	speedMult := evaderSpeedMult(defenders, fallbackSpeed, speedBonus)
	for _, entry := range inFlight {
		if entry != nil {
			entry.ship.SpeedMult = speedMult
		}
	}
}
