import re
from datetime import datetime
from dataclasses import dataclass, field

from client_time import parse_created_at

@dataclass
class SpeciesInfo:
    id: str
    name: str
    color: str

@dataclass
class SimConfigCreate:
    title: str
    description: str = ""
    author: str = "anonymous"

    def __post_init__(self):
        if len(self.title) > 80:
            raise ValueError("title too long")
        if len(self.description) > 400:
            raise ValueError("description too long")
        if len(self.author) > 60:
            raise ValueError("author too long")

@dataclass
class LeaderboardSubmit:
    player_id: str
    username: str
    time_seconds: float
    algorithm: list = field(default_factory=list)

    def __post_init__(self):
        if not isinstance(self.player_id, str) or len(self.player_id) != 36:
            raise ValueError("player_id must be exactly 36 characters")
        if not isinstance(self.username, str) or not (1 <= len(self.username) <= 30):
            raise ValueError("username must be between 1 and 30 characters")
        if not isinstance(self.time_seconds, (int, float)) or not (2.0 <= self.time_seconds <= 90.0):
            raise ValueError("time_seconds must be between 2.0 and 90.0")
        self.time_seconds = float(self.time_seconds)

GENOME_SWITCH_LEVELS = ("farp4", "farp5", "farp7", "farp8")
MAX_GENOME_STAGES = 9
GENOME_NAME_MAX_LENGTH = 24
GENOME_COLOR_PATTERN = re.compile(r"^[0-9a-fA-F]{6}$")


def validate_genome_schedule(schedule, level_id):
    if not isinstance(schedule, list):
        raise ValueError("genome_schedule must be a list")
    if len(schedule) > 1 and level_id not in GENOME_SWITCH_LEVELS:
        raise ValueError("genome switches are only allowed on levels 4 and up")
    if len(schedule) > MAX_GENOME_STAGES:
        raise ValueError("genome_schedule must not exceed %d stages" % MAX_GENOME_STAGES)
    previous = None
    for stage in schedule:
        if not isinstance(stage, dict):
            raise ValueError("each genome stage must be an object")
        name = stage.get("name")
        if not isinstance(name, str) or not (1 <= len(name) <= GENOME_NAME_MAX_LENGTH):
            raise ValueError("genome stage name must be between 1 and %d characters" % GENOME_NAME_MAX_LENGTH)
        if not isinstance(stage.get("algorithm"), list):
            raise ValueError("genome stage algorithm must be a list")
        color = stage.get("color")
        if color is not None and (not isinstance(color, str) or not GENOME_COLOR_PATTERN.match(color)):
            raise ValueError("genome stage color must be a six digit hex color")
        at_defenders = stage.get("at_defenders")
        if isinstance(at_defenders, bool) or not isinstance(at_defenders, int) or at_defenders < 0:
            raise ValueError("genome stage at_defenders must be a whole number")
        if previous is not None and at_defenders >= previous:
            raise ValueError("each genome switch must happen at fewer defenders than the last")
        previous = at_defenders


@dataclass
class EvaluationSubmit:
    player_id: str
    username: str
    level_id: str = "farp"
    algorithm: list = field(default_factory=list)
    placements: list = field(default_factory=list)
    trials: int = 100
    game_version: str = "v0.0.4"
    collisions: bool = False
    genome_schedule: list = field(default_factory=list)
    created_at: str = ""

    def __post_init__(self):
        self.created_at = parse_created_at(self.created_at)
        self.collisions = bool(self.collisions)
        validate_genome_schedule(self.genome_schedule, self.level_id)
        if not isinstance(self.player_id, str) or len(self.player_id) != 36:
            raise ValueError("player_id must be exactly 36 characters")
        if not isinstance(self.username, str) or not (1 <= len(self.username) <= 30):
            raise ValueError("username must be between 1 and 30 characters")
        if not isinstance(self.level_id, str) or not (1 <= len(self.level_id) <= 40):
            raise ValueError("level_id must be between 1 and 40 characters")
        if not isinstance(self.game_version, str) or len(self.game_version) > 20:
            raise ValueError("game_version must be a string up to 20 characters")
        if not isinstance(self.algorithm, list):
            raise ValueError("algorithm must be a list")
        if not isinstance(self.placements, list):
            raise ValueError("placements must be a list")
        defender_options = DEFENDER_COUNT_OPTIONS.get(self.level_id)
        if defender_options is not None:
            if len(self.placements) not in defender_options:
                choices = ", ".join(str(count) for count in defender_options)
                raise ValueError("placements must hold one of %s defenders" % choices)
        elif len(self.placements) > placement_limit_for(self.level_id):
            raise ValueError("placements must not exceed %d defenders" % placement_limit_for(self.level_id))
        self.trials = max(100, int(self.trials))
        if self.trials > 500:
            raise ValueError("trials must not exceed 500")


DEFAULT_PLACEMENT_LIMIT = 6
TRAINING_PLACEMENT_LIMIT = 20
PLACEMENT_LIMITS = {"farp1": 20}
SCATTER_DEFENDER_COUNTS = (5, 25, 50, 100, 250, 500)
ATTRITION_DEFENDER_COUNTS = (5, 10, 15, 20)
DEFENDER_COUNT_OPTIONS = {
    "farp2": SCATTER_DEFENDER_COUNTS,
    "farp3": SCATTER_DEFENDER_COUNTS,
    "farp4": ATTRITION_DEFENDER_COUNTS,
    "farp5": ATTRITION_DEFENDER_COUNTS,
}


def placement_limit_for(level_id):
    return PLACEMENT_LIMITS.get(level_id, DEFAULT_PLACEMENT_LIMIT)

@dataclass
class TrainingScoreSubmit:
    player_id: str
    username: str
    circliness: float
    algorithm: list = field(default_factory=list)
    placements: list = field(default_factory=list)
    game_version: str = "v0.0.10"
    created_at: str = ""

    def __post_init__(self):
        self.created_at = parse_created_at(self.created_at)
        if not isinstance(self.player_id, str) or len(self.player_id) != 36:
            raise ValueError("player_id must be exactly 36 characters")
        if not isinstance(self.username, str) or not (1 <= len(self.username) <= 30):
            raise ValueError("username must be between 1 and 30 characters")
        if isinstance(self.circliness, bool) or not isinstance(self.circliness, (int, float)):
            raise ValueError("circliness must be a number")
        if not (0.0 <= self.circliness <= 1.0):
            raise ValueError("circliness must be between 0 and 1")
        self.circliness = float(self.circliness)
        if not isinstance(self.game_version, str) or len(self.game_version) > 20:
            raise ValueError("game_version must be a string up to 20 characters")
        if not isinstance(self.algorithm, list):
            raise ValueError("algorithm must be a list")
        if not isinstance(self.placements, list):
            raise ValueError("placements must be a list")
        if not (2 <= len(self.placements) <= TRAINING_PLACEMENT_LIMIT):
            raise ValueError("placements must hold between 2 and %d defenders" % TRAINING_PLACEMENT_LIMIT)


MAX_RUN_SECONDS = 180
MAX_RUN_FPS = 60
MAX_RUN_FRAMES = MAX_RUN_SECONDS * MAX_RUN_FPS + 60
VALID_RUN_OUTCOMES = ("win", "lose", "timeout")

# frame_slots pins how many ships a frame holds. Left None, a frame is the
# submitted placements plus the one ship the player flies.
DEFAULT_RUN_LIMITS = {"max_ships": 6, "max_seconds": MAX_RUN_SECONDS, "frame_slots": None}

# Level 6 flies a leader against two milling swarms and level 7 records two
# assaults back to back, so both record far more ships than the defense levels
# and run for longer. Level 7 records over a fixed layout instead: one slot per
# defender in the chosen line, then one per evader a planet faces, then the
# flown shuttle, with the slots a fight is not using sent as -1.
RUN_LIMITS = {
    "farp6": {"max_ships": 24, "max_seconds": 300, "frame_slots": None},
    "farp7": {"max_ships": 40, "max_seconds": 300, "frame_slots": None, "defender_options": (10, 25), "planets": 2},
    "farp8": {"max_ships": 60, "max_seconds": 400, "frame_slots": None, "defender_options": (10, 25, 50), "planets": 3},
}


def supply_evaders_per_planet(defenders, planets):
    return defenders // planets


def supply_frame_slots(defenders, planets):
    return defenders + supply_evaders_per_planet(defenders, planets) + 1


def run_limits_for(level_id):
    return RUN_LIMITS.get(level_id, DEFAULT_RUN_LIMITS)


@dataclass
class RunSubmit:
    player_id: str
    username: str
    level_id: str
    run: dict
    algorithm: list = field(default_factory=list)
    placements: list = field(default_factory=list)
    game_version: str = "v0.0.4"
    genome_schedule: list = field(default_factory=list)
    created_at: str = ""

    def __post_init__(self):
        self.created_at = parse_created_at(self.created_at)
        validate_genome_schedule(self.genome_schedule, self.level_id)
        if not isinstance(self.player_id, str) or len(self.player_id) != 36:
            raise ValueError("player_id must be exactly 36 characters")
        if not isinstance(self.username, str) or not (1 <= len(self.username) <= 30):
            raise ValueError("username must be between 1 and 30 characters")
        if not isinstance(self.level_id, str) or not (1 <= len(self.level_id) <= 40):
            raise ValueError("level_id must be between 1 and 40 characters")
        if not isinstance(self.game_version, str) or len(self.game_version) > 20:
            raise ValueError("game_version must be a string up to 20 characters")
        if not isinstance(self.algorithm, list):
            raise ValueError("algorithm must be a list")
        limits = run_limits_for(self.level_id)
        max_ships = limits["max_ships"]
        max_seconds = limits["max_seconds"]
        max_frames = max_seconds * MAX_RUN_FPS + 60

        if not isinstance(self.placements, list):
            raise ValueError("placements must be a list")
        if len(self.placements) > max_ships:
            raise ValueError("placements must not exceed %d ships" % max_ships)
        if not isinstance(self.run, dict):
            raise ValueError("run must be an object")

        outcome = self.run.get("outcome")
        if outcome not in VALID_RUN_OUTCOMES:
            raise ValueError("run.outcome must be one of %s" % (VALID_RUN_OUTCOMES,))

        frames = self.run.get("frames")
        if not isinstance(frames, list) or not frames:
            raise ValueError("run.frames must be a non-empty list")
        if len(frames) > max_frames:
            raise ValueError("run.frames must not exceed %d frames" % max_frames)

        slots = limits.get("frame_slots")
        defender_options = limits.get("defender_options")
        if defender_options:
            defenders = self.run.get("defenders")
            if defenders not in defender_options or len(self.placements) > defenders:
                choices = ", ".join(str(count) for count in defender_options)
                raise ValueError("run.defenders must be one of %s and match the placements" % choices)
            slots = supply_frame_slots(defenders, limits["planets"])
        width = slots * 3 if slots else len(self.placements) * 3 + 3
        for frame in frames:
            if not isinstance(frame, list) or len(frame) != width:
                raise ValueError("each run frame must hold %d values" % width)

        fps = int(self.run.get("fps", 30))
        if not (1 <= fps <= MAX_RUN_FPS):
            raise ValueError("run.fps must be between 1 and %d" % MAX_RUN_FPS)
        self.run["fps"] = fps

        goal_time = float(self.run.get("goal_time", -1.0))
        if goal_time > max_seconds:
            raise ValueError("run.goal_time must not exceed %d seconds" % max_seconds)
        if len(frames) / fps > max_seconds + 5:
            raise ValueError("run must not exceed %d seconds" % max_seconds)

        switches = self.run.get("genome_switches", [])
        if not isinstance(switches, list) or len(switches) >= MAX_GENOME_STAGES:
            raise ValueError("run.genome_switches must be a list of at most %d frames" % (MAX_GENOME_STAGES - 1))
        for frame_index in switches:
            if isinstance(frame_index, bool) or not isinstance(frame_index, int) or not (0 <= frame_index <= len(frames)):
                raise ValueError("run.genome_switches must hold frame indexes within the run")

        stats = self.run.get("stats")
        if stats is not None:
            if not isinstance(stats, dict):
                raise ValueError("run.stats must be an object")
            self.run["stats"] = {
                str(key)[:40]: float(value)
                for key, value in list(stats.items())[:24]
                if isinstance(value, (int, float))
            }


MAX_SURVIVE_SECONDS = 180
MAX_APM_SAMPLES = 240
VALID_SURVIVE_OUTCOMES = ("player1", "player2", "tie")
SURVIVE_PLAYER_FIELDS = (
    "evaders_through",
    "defenders_at_end",
    "herded_total",
    "freezes_used",
    "actions",
    "apm_peak",
)


@dataclass
class SurviveMatchSubmit:
    player_id: str
    username: str
    outcome: str
    players: list = field(default_factory=list)
    duration: int = 0
    game_version: str = "v0.0.5"
    apm_bucket_seconds: int = 5
    apm_times: list = field(default_factory=list)
    apm_player1: list = field(default_factory=list)
    apm_player2: list = field(default_factory=list)
    evaders_spawned: int = 0
    wild_remaining: int = 0
    first_target: int = 1
    created_at: str = ""

    def __post_init__(self):
        self.created_at = parse_created_at(self.created_at)
        if not isinstance(self.player_id, str) or len(self.player_id) != 36:
            raise ValueError("player_id must be exactly 36 characters")
        if not isinstance(self.username, str) or not (1 <= len(self.username) <= 30):
            raise ValueError("username must be between 1 and 30 characters")
        if not isinstance(self.game_version, str) or len(self.game_version) > 20:
            raise ValueError("game_version must be a string up to 20 characters")
        if self.outcome not in VALID_SURVIVE_OUTCOMES:
            raise ValueError("outcome must be one of %s" % (VALID_SURVIVE_OUTCOMES,))

        self.duration = int(self.duration)
        if not (0 <= self.duration <= MAX_SURVIVE_SECONDS):
            raise ValueError("duration must be between 0 and %d seconds" % MAX_SURVIVE_SECONDS)

        if not isinstance(self.players, list) or len(self.players) != 2:
            raise ValueError("players must hold exactly 2 entries")
        self.players = [self._clean_player(entry, slot + 1) for slot, entry in enumerate(self.players)]

        self.apm_bucket_seconds = int(self.apm_bucket_seconds)
        if not (1 <= self.apm_bucket_seconds <= 60):
            raise ValueError("apm_bucket_seconds must be between 1 and 60")

        self.apm_times = self._clean_series(self.apm_times, "apm_times")
        self.apm_player1 = self._clean_series(self.apm_player1, "apm_player1")
        self.apm_player2 = self._clean_series(self.apm_player2, "apm_player2")
        if len(self.apm_player1) != len(self.apm_times) or len(self.apm_player2) != len(self.apm_times):
            raise ValueError("apm series must be the same length as apm_times")

        self.evaders_spawned = max(0, int(self.evaders_spawned))
        self.wild_remaining = max(0, int(self.wild_remaining))
        self.first_target = 2 if int(self.first_target) == 2 else 1

    def _clean_series(self, values, label):
        if not isinstance(values, list):
            raise ValueError("%s must be a list" % label)
        if len(values) > MAX_APM_SAMPLES:
            raise ValueError("%s must not exceed %d samples" % (label, MAX_APM_SAMPLES))
        return [max(0, int(value)) for value in values]

    def _clean_player(self, entry, slot):
        if not isinstance(entry, dict):
            raise ValueError("each player entry must be an object")
        name = str(entry.get("name", "")).strip() or "Player %d" % slot
        cleaned = {"slot": slot, "name": name[:30]}
        for key in SURVIVE_PLAYER_FIELDS:
            cleaned[key] = max(0, int(entry.get(key, 0)))
        cleaned["apm_average"] = max(0.0, round(float(entry.get("apm_average", 0.0)), 1))
        return cleaned
