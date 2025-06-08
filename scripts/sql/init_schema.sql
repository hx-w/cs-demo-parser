-- ENUM Types
CREATE TYPE cs2_team AS ENUM ('Terrorists', 'CounterTerrorists', 'Spectator', 'Unassigned');
CREATE TYPE cs2_weapon_class AS ENUM ('Pistol', 'SMG', 'Rifle', 'SniperRifle', 'Heavy', 'Grenade', 'Knife', 'C4', 'Equipment', 'Unknown');
CREATE TYPE cs2_bomb_event_type AS ENUM ('PlantBegin', 'Planted', 'DefuseStart', 'Defused', 'Exploded');
CREATE TYPE cs2_round_end_reason AS ENUM (
    'TargetBombed', 'CTsWin', 'TerroristsWin', 'TargetSaved', 'AllTerroristsEliminated', 'AllCTsEliminated', 'BombDefused', 'RoundDraw'
);
CREATE TYPE cs2_hitgroup AS ENUM ('Generic', 'Head', 'Chest', 'Stomach', 'LeftArm', 'RightArm', 'LeftLeg', 'RightLeg', 'Gear', 'Neck');

-- Static Data Tables
CREATE TABLE IF NOT EXISTS static_weapons (
    id INTEGER PRIMARY KEY, -- demoinfocs.common.EquipmentElement 的枚举值
    name VARCHAR(255) NOT NULL UNIQUE, -- e.g., "weapon_ak47"
    class cs2_weapon_class NOT NULL -- e.g., 'Rifle'
);

-- Core Entity Tables
CREATE TABLE IF NOT EXISTS matches (
    id BIGSERIAL PRIMARY KEY,
    demo_file_path TEXT NOT NULL UNIQUE,
    map_name VARCHAR(255) NOT NULL,
    tick_rate INTEGER NOT NULL,
    duration_ticks INTEGER NOT NULL,
    parser_version VARCHAR(50) NOT NULL,
    parsed_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS players (
    steam_id64 BIGINT PRIMARY KEY,
    name TEXT, -- 存储玩家最后一次被记录的名称
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS match_participants (
    id BIGSERIAL PRIMARY KEY,
    match_id BIGINT NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    player_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
    initial_team cs2_team NOT NULL,
    UNIQUE (match_id, player_steam_id64)
);

CREATE TABLE IF NOT EXISTS rounds (
    id BIGSERIAL PRIMARY KEY,
    match_id BIGINT NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    round_number INTEGER NOT NULL,
    start_tick INTEGER NOT NULL,
    end_tick INTEGER,
    winner_team cs2_team,
    end_reason cs2_round_end_reason,
    UNIQUE (match_id, round_number)
);

-- Event Tables
CREATE TABLE IF NOT EXISTS kill_events (
    id BIGSERIAL PRIMARY KEY,
    round_id BIGINT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    tick INTEGER NOT NULL,
    attacker_steam_id64 BIGINT REFERENCES players(steam_id64), -- NULL if world damage
    attacker_team cs2_team, -- Denormalized for easier queries
    victim_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
    victim_team cs2_team, -- Denormalized for easier queries
    assister_steam_id64 BIGINT REFERENCES players(steam_id64),
    weapon_id INTEGER REFERENCES static_weapons(id),
    is_headshot BOOLEAN NOT NULL,
    is_wallbang BOOLEAN NOT NULL,
    is_entry_kill BOOLEAN DEFAULT FALSE,
    is_trade_kill BOOLEAN DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS damage_events (
    id BIGSERIAL PRIMARY KEY,
    round_id BIGINT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    tick INTEGER NOT NULL,
    attacker_steam_id64 BIGINT REFERENCES players(steam_id64), -- Can be NULL
    victim_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
    weapon_id INTEGER REFERENCES static_weapons(id),
    hitgroup cs2_hitgroup NOT NULL,
    health_damage INTEGER NOT NULL,
    armor_damage INTEGER NOT NULL,
    is_fatal BOOLEAN NOT NULL
);

CREATE TABLE IF NOT EXISTS player_snapshots (
    id BIGSERIAL PRIMARY KEY,
    match_id BIGINT NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    round_id BIGINT REFERENCES rounds(id) ON DELETE CASCADE,
    tick INTEGER NOT NULL,
    player_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
    team cs2_team NOT NULL,
    pos_x REAL, pos_y REAL, pos_z REAL,
    view_angle_yaw REAL,
    view_angle_pitch REAL,
    health SMALLINT,
    armor SMALLINT,
    has_helmet BOOLEAN,
    money INTEGER,
    active_weapon_id INTEGER REFERENCES static_weapons(id),
    is_crouching BOOLEAN,
    is_walking BOOLEAN,
    trigger_event_type VARCHAR(50),
    trigger_event_id BIGINT
);

CREATE TABLE IF NOT EXISTS utility_events (
    id BIGSERIAL PRIMARY KEY,
    round_id BIGINT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    tick INTEGER NOT NULL,
    thrower_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
    thrower_snapshot_id BIGINT REFERENCES player_snapshots(id) ON DELETE SET NULL, -- Link to the thrower's state
    utility_id INTEGER NOT NULL REFERENCES static_weapons(id),
    throw_pos_x REAL, throw_pos_y REAL, throw_pos_z REAL,
    land_pos_x REAL, land_pos_y REAL, land_pos_z REAL
);

CREATE TABLE IF NOT EXISTS flash_effects (
    id BIGSERIAL PRIMARY KEY,
    utility_event_id BIGINT NOT NULL REFERENCES utility_events(id) ON DELETE CASCADE,
    flashed_player_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
    blind_duration_ms INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS fire_effects (
    id BIGSERIAL PRIMARY KEY,
    utility_event_id BIGINT NOT NULL REFERENCES utility_events(id) ON DELETE CASCADE,
    start_tick INTEGER NOT NULL,
    end_tick INTEGER,
    center_x REAL, center_y REAL, center_z REAL,
    radius REAL
);

CREATE TABLE IF NOT EXISTS smoke_effects (
    id BIGSERIAL PRIMARY KEY,
    utility_event_id BIGINT NOT NULL REFERENCES utility_events(id) ON DELETE CASCADE,
    start_tick INTEGER NOT NULL,
    end_tick INTEGER,
    pos_x REAL, pos_y REAL, pos_z REAL
);

CREATE TABLE IF NOT EXISTS bomb_events (
    id BIGSERIAL PRIMARY KEY,
    round_id BIGINT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    tick INTEGER NOT NULL,
    player_steam_id64 BIGINT REFERENCES players(steam_id64), -- Can be NULL for events like BombExplode
    event_type cs2_bomb_event_type NOT NULL,
    site VARCHAR(1) -- 'A' or 'B'
);

CREATE INDEX IF NOT EXISTS idx_snapshots_match_tick_player ON player_snapshots(match_id, tick, player_steam_id64);
CREATE INDEX IF NOT EXISTS idx_kill_events_round_id ON kill_events(round_id);
CREATE INDEX IF NOT EXISTS idx_damage_events_round_id ON damage_events(round_id);
CREATE INDEX IF NOT EXISTS idx_utility_events_round_id ON utility_events(round_id);
CREATE INDEX IF NOT EXISTS idx_bomb_events_round_id ON bomb_events(round_id);
