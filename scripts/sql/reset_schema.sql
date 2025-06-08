-- Drop tables in reverse order of dependency
DROP TABLE IF EXISTS player_snapshots, flash_effects, fire_effects, smoke_effects, bomb_events, damage_events, kill_events, utility_events, rounds, match_participants, players, matches, static_weapons CASCADE;

-- Drop ENUM types
DROP TYPE IF EXISTS cs2_team, cs2_weapon_class, cs2_bomb_event_type, cs2_round_end_reason, cs2_hitgroup;
