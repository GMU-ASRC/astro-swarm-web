import random

from config import Config
from database import db
from models import AppSetting

ENEMY_X_KEY = "enemy_start_x"
ENEMY_Y_KEY = "enemy_start_y"
SWEEP_MAX_KEY = "sweep_max"
SWEEP_TRIALS_KEY = "sweep_trials"
SEED_KEY = "eval_seed"
GAME_VERSION_KEY = "required_game_version"

CURRENT_GAME_VERSION = "v0.0.10"

SEED_MIN = 1
SEED_MAX = 2147483647

SWEEP_SEED_OFFSET = 100000
SWEEP_SEED_STRIDE = 1000000
SWEEP_MATCH_OFFSET = 500000

LEVELS = [
    {"id": "farp1", "name": "Level 1 - Defense (Place)"},
    {"id": "farp2", "name": "Level 2 - Defense (Scatter)"},
    {"id": "farp3", "name": "Level 3 - Defense (Waves)"},
    {"id": "farp4", "name": "Level 4 - Defense (Attrition)"},
    {"id": "farp5", "name": "Level 5 - Defense (Siege)"},
]

# Levels whose entries are player-piloted runs: the worker renders the recorded
# run into a replay instead of simulating anything.
PILOT_LEVELS = [
    {"id": "farp6", "name": "Level 6 - Swarm (Merge)"},
    {"id": "farp7", "name": "Level 7 - Supply (Allocation)"},
    {"id": "farp8", "name": "Level 8 - Triad (Three planets)"},
    {"id": "farp9", "name": "Pilot - Evasion (Hidden)"},
]

# Level 7 splits one force across two planets and records both assaults, so its
# entry carries two garrisons and two fights rather than one.
SUPPLY_LEVELS = ["farp7", "farp8"]
SWARM_LEVELS = ["farp6"]

# Levels 1 to 5 grade a stream of evaders against one line rather than a single
# approach, so they get their own trial and sweep budget.
ASSAULT_LEVELS = ["farp1", "farp2", "farp3", "farp4", "farp5"]
ATTRITION_LEVELS = ["farp4", "farp5"]
ASSAULT_TRIALS = 100
ASSAULT_CLEAN_STREAK = 3
ASSAULT_SWEEP_MAX = 40
STREAM_LEVELS = ["farp1", "farp2"]
STREAM_SWEEP_MAX = 100
ASSAULT_SWEEP_TRIALS = 20
SIEGE_EVADERS = 5

LEVEL_ALIASES = {
    "farp1": ["farp1", "farp"],
}


def level_ids_for(level_id):
    return LEVEL_ALIASES.get(level_id, [level_id])


def is_benchmark_level(level_id):
    return any(level["id"] == level_id for level in LEVELS)


def get_required_game_version():
    stored = _get(GAME_VERSION_KEY)
    if stored is None or not str(stored).strip():
        return CURRENT_GAME_VERSION
    return str(stored).strip()


def set_required_game_version(version):
    cleaned = str(version).strip()
    if not cleaned:
        raise ValueError("version is required")
    _set(GAME_VERSION_KEY, cleaned)
    return cleaned


def version_is_current(version):
    return str(version or "").strip().lower() == get_required_game_version().lower()


def is_pilot_level(level_id):
    return any(level["id"] == level_id for level in PILOT_LEVELS)


def is_supply_level(level_id):
    return level_id in SUPPLY_LEVELS


def is_swarm_level(level_id):
    return level_id in SWARM_LEVELS


def is_assault_level(level_id):
    return level_id in ASSAULT_LEVELS


def assault_sweep_max(level_id):
    return STREAM_SWEEP_MAX if level_id in STREAM_LEVELS else ASSAULT_SWEEP_MAX


def has_attrition(level_id):
    return level_id in ATTRITION_LEVELS


def _get(key):
    setting = db.session.get(AppSetting, key)
    if setting is None:
        return None
    return setting.value


def _set(key, value):
    setting = db.session.get(AppSetting, key)
    if setting is None:
        db.session.add(AppSetting(key=key, value=str(value)))
    else:
        setting.value = str(value)
    db.session.commit()


def get_enemy_start():
    def read(key, default):
        value = _get(key)
        if value is None:
            return default
        try:
            return float(value)
        except (TypeError, ValueError):
            return default

    return read(ENEMY_X_KEY, Config.EVAL_ENEMY_X), read(ENEMY_Y_KEY, Config.EVAL_ENEMY_Y)


def set_enemy_start(x, y):
    x = float(x)
    y = float(y)
    _set(ENEMY_X_KEY, x)
    _set(ENEMY_Y_KEY, y)
    return x, y


def _read_int(key, default, low, high):
    value = _get(key)
    if value is None:
        return default
    try:
        return max(low, min(high, int(value)))
    except (TypeError, ValueError):
        return default


def get_sweep_max():
    return _read_int(SWEEP_MAX_KEY, Config.EVAL_SWEEP_MAX, 1, 1000)


def get_sweep_trials():
    return _read_int(SWEEP_TRIALS_KEY, Config.EVAL_SWEEP_TRIALS, 1, 1000)


def set_sweep_params(sweep_max=None, sweep_trials=None):
    if sweep_max is not None:
        _set(SWEEP_MAX_KEY, max(1, min(1000, int(sweep_max))))
    if sweep_trials is not None:
        _set(SWEEP_TRIALS_KEY, max(1, min(1000, int(sweep_trials))))
    return get_sweep_max(), get_sweep_trials()


def get_seed():
    return _read_int(SEED_KEY, Config.EVAL_SEED, SEED_MIN, SEED_MAX)


def set_seed(seed):
    _set(SEED_KEY, max(SEED_MIN, min(SEED_MAX, int(seed))))
    return get_seed()


def regenerate_seed():
    return set_seed(random.randint(SEED_MIN, SEED_MAX))


def sweep_trial_seed(trial):
    return get_seed() + SWEEP_SEED_OFFSET + trial * SWEEP_SEED_STRIDE


def get_sweep_trial_seeds():
    return [
        {"trial": trial + 1, "seed": sweep_trial_seed(trial)}
        for trial in range(get_sweep_trials())
    ]


def get_level_enabled(level_id):
    value = _get("level_enabled_%s" % level_id)
    if value is None:
        return True
    return value == "1"


def set_level_enabled(level_id, enabled):
    _set("level_enabled_%s" % level_id, "1" if enabled else "0")
    return get_level_enabled(level_id)


def get_levels():
    return [
        {"id": level["id"], "name": level["name"], "enabled": get_level_enabled(level["id"])}
        for level in LEVELS + PILOT_LEVELS
    ]
