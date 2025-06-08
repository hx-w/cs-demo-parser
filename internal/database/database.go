package database

import (
	"context"
	"cs2demoparser/internal/models"
	"fmt"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/events"
)

// NewConnection establishes a new database connection.
func NewConnection() (*pgx.Conn, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, errors.New("DATABASE_URL environment variable is not set")
	}

	config, err := pgx.ParseConfig(dbURL)
	if err != nil {
		return nil, fmt.Errorf("unable to parse database URL: %w", err)
	}
	// Use simple protocol to avoid issues with connection poolers like Neon's pgbouncer.
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	conn, err := pgx.ConnectConfig(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("unable to connect to database: %w", err)
	}
	return conn, nil
}

// RegisterCustomTypes loads the custom ENUM types from the DB and registers them with the pgx connection's type map.
func RegisterCustomTypes(conn *pgx.Conn) error {
	customTypes := []string{
		"cs2_team",
		"cs2_weapon_class",
		"cs2_bomb_event_type",
		"cs2_round_end_reason",
		"cs2_hitgroup",
	}

	for _, typeName := range customTypes {
		t, err := conn.LoadType(context.Background(), typeName)
		if err != nil {
			return fmt.Errorf("failed to load type %s: %w", typeName, err)
		}
		conn.TypeMap().RegisterType(t)
	}

	return nil
}

// GetStaticWeaponIDs retrieves all weapon IDs from the static_weapons table.
func GetStaticWeaponIDs(ctx context.Context, tx pgx.Tx) ([]int, error) {
	query := `SELECT id FROM static_weapons;`
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query static weapon IDs: %w", err)
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan static weapon ID: %w", err)
		}
		ids = append(ids, id)
	}

	return ids, rows.Err()
}

// TeamToString converts demoinfocs.common.Team to a string that matches the ENUM.
func TeamToString(t common.Team) string {
	switch t {
	case common.TeamTerrorists:
		return string(models.TeamTerrorists)
	case common.TeamCounterTerrorists:
		return string(models.TeamCT)
	case common.TeamSpectators:
		return string(models.TeamSpectator)
	default:
		return string(models.TeamUnassigned)
	}
}

// RoundEndReasonToString converts events.RoundEndReason to a string that matches the ENUM.
func RoundEndReasonToString(r events.RoundEndReason) string {
	switch r {
	case events.RoundEndReasonTargetBombed:
		return string(models.RER_TargetBombed)
	case events.RoundEndReasonCTWin:
		return string(models.RER_CTsWin)
	case events.RoundEndReasonTerroristsWin:
		return string(models.RER_TerroristsWin)
	case events.RoundEndReasonTargetSaved:
		return string(models.RER_TargetSaved)
	case events.RoundEndReasonBombDefused:
		return string(models.RER_BombDefused)
	case events.RoundEndReasonDraw:
		return string(models.RER_RoundDraw)
	default:
		// Fallback for other reasons like AllTerroristsEliminated, etc.
		return fmt.Sprintf("%v", r)
	}
}

// CreateMatch creates a new match record and returns its ID.
func CreateMatch(ctx context.Context, tx pgx.Tx, match *models.Match) (int64, error) {
	query := `
		INSERT INTO matches (demo_file_path, map_name, tick_rate, duration_ticks, parser_version, parsed_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id;
	`
	var matchID int64
	err := tx.QueryRow(ctx, query,
		match.DemoFilePath,
		match.MapName,
		match.TickRate,
		match.DurationTicks,
		match.ParserVersion,
		match.ParsedAt,
	).Scan(&matchID)
	if err != nil {
		return 0, fmt.Errorf("failed to insert match: %w", err)
	}
	return matchID, nil
}

// CreateOrUpdatePlayer creates a new player or updates their name and last_seen_at if they exist.
func CreateOrUpdatePlayer(ctx context.Context, tx pgx.Tx, player *models.Player) error {
	player.LastSeenAt = time.Now()
	query := `
		INSERT INTO players (steam_id64, name, last_seen_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (steam_id64) DO UPDATE SET
			name = EXCLUDED.name,
			last_seen_at = EXCLUDED.last_seen_at;
	`
	_, err := tx.Exec(ctx, query, player.SteamID64, player.Name, player.LastSeenAt)
	return err
}

// CreateMatchParticipant links a player to a match.
func CreateMatchParticipant(ctx context.Context, tx pgx.Tx, participant *models.MatchParticipant) error {
	query := fmt.Sprintf(`
		INSERT INTO match_participants (match_id, player_steam_id64, initial_team)
		VALUES (%d, %d, '%s');
	`, participant.MatchID, participant.PlayerSteamID64, participant.InitialTeam)
	_, err := tx.Exec(ctx, query)
	return err
}

// CreateFireEffect creates a new fire effect event and returns its ID.
func CreateFireEffect(ctx context.Context, tx pgx.Tx, effect *models.FireEffect) (int64, error) {
	query := `
		INSERT INTO fire_effects (utility_event_id, start_tick, center_x, center_y, center_z, radius)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id;
	`
	var effectID int64
	err := tx.QueryRow(ctx, query,
		effect.UtilityEventID,
		effect.StartTick,
		effect.CenterX,
		effect.CenterY,
		effect.CenterZ,
		effect.Radius,
	).Scan(&effectID)
	return effectID, err
}

// UpdateFireEffectEndTick updates the end tick of a fire effect.
func UpdateFireEffectEndTick(ctx context.Context, tx pgx.Tx, effectID int64, endTick int) error {
	query := `
		UPDATE fire_effects
		SET end_tick = $1
		WHERE id = $2;
	`
	_, err := tx.Exec(ctx, query, endTick, effectID)
	return err
}

// CreateSmokeEffect creates a new smoke effect event and returns its ID.
func CreateSmokeEffect(ctx context.Context, tx pgx.Tx, effect *models.SmokeEffect) (int64, error) {
	query := `
		INSERT INTO smoke_effects (utility_event_id, start_tick, pos_x, pos_y, pos_z)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id;
	`
	var effectID int64
	err := tx.QueryRow(ctx, query,
		effect.UtilityEventID,
		effect.StartTick,
		effect.PosX,
		effect.PosY,
		effect.PosZ,
	).Scan(&effectID)
	return effectID, err
}

// UpdateSmokeEffectEndTick updates the end tick of a smoke effect.
func UpdateSmokeEffectEndTick(ctx context.Context, tx pgx.Tx, effectID int64, endTick int) error {
	query := `
		UPDATE smoke_effects
		SET end_tick = $1
		WHERE id = $2;
	`
	_, err := tx.Exec(ctx, query, endTick, effectID)
	return err
}

// UpdateUtilityEventLandPos updates the landing position of a utility grenade.
func UpdateUtilityEventLandPos(ctx context.Context, tx pgx.Tx, utilityEventID int64, x, y, z float32) error {
	query := `
		UPDATE utility_events
		SET land_pos_x = $1, land_pos_y = $2, land_pos_z = $3
		WHERE id = $4;
	`
	_, err := tx.Exec(ctx, query, x, y, z, utilityEventID)
	return err
}

// CreateRound creates a new round and returns its ID.
func CreateRound(ctx context.Context, tx pgx.Tx, round *models.Round) (int64, error) {
	query := `
		INSERT INTO rounds (match_id, round_number, start_tick)
		VALUES ($1, $2, $3)
		RETURNING id;
	`
	var roundID int64
	err := tx.QueryRow(ctx, query,
		round.MatchID,
		round.RoundNumber,
		round.StartTick,
	).Scan(&roundID)
	return roundID, err
}

// UpdateRound updates the end details of a round.
func UpdateRound(ctx context.Context, tx pgx.Tx, round *models.Round) error {
	query := fmt.Sprintf(`
		UPDATE rounds
		SET end_tick = %d, winner_team = '%s', end_reason = '%s'
		WHERE id = %d;
	`, round.EndTick, round.WinnerTeam, round.EndReason, round.ID)
	_, err := tx.Exec(ctx, query)
	return err
}

// CreateKillEvent creates a new kill event and returns its ID.
func CreateKillEvent(ctx context.Context, tx pgx.Tx, kill *models.KillEvent) (int64, error) {
	query := `
		INSERT INTO kill_events (round_id, tick, attacker_steam_id64, attacker_team, victim_steam_id64, victim_team, assister_steam_id64, weapon_id, is_headshot, is_wallbang, is_entry_kill, is_trade_kill)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id;
	`
	var killID int64
	err := tx.QueryRow(ctx, query,
		kill.RoundID,
		kill.Tick,
		kill.AttackerSteamID64,
		kill.AttackerTeam,
		kill.VictimSteamID64,
		kill.VictimTeam,
		kill.AssisterSteamID64,
		kill.WeaponID,
		kill.IsHeadshot,
		kill.IsWallbang,
		kill.IsEntryKill,
		kill.IsTradeKill,
	).Scan(&killID)
	return killID, err
}

// CreateBombEvent creates a new bomb event and returns its ID.
func CreateBombEvent(ctx context.Context, tx pgx.Tx, event *models.BombEvent) (int64, error) {
	query := `
		INSERT INTO bomb_events (round_id, tick, player_steam_id64, event_type, site)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id;
	`
	var eventID int64
	err := tx.QueryRow(ctx, query,
		event.RoundID,
		event.Tick,
		event.PlayerSteamID64,
		event.EventType,
		event.Site,
	).Scan(&eventID)
	return eventID, err
}

// CreateUtilityEvent creates a new utility event and returns its ID.
func CreateUtilityEvent(ctx context.Context, tx pgx.Tx, utility *models.UtilityEvent) (int64, error) {
	query := `
		INSERT INTO utility_events (round_id, tick, thrower_steam_id64, thrower_snapshot_id, utility_id, throw_pos_x, throw_pos_y, throw_pos_z, land_pos_x, land_pos_y, land_pos_z)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id;
	`
	var utilityEventID int64
	err := tx.QueryRow(ctx, query,
		utility.RoundID,
		utility.Tick,
		utility.ThrowerSteamID64,
		utility.ThrowerSnapshotID,
		utility.UtilityID,
		utility.ThrowPosX,
		utility.ThrowPosY,
		utility.ThrowPosZ,
		utility.LandPosX,
		utility.LandPosY,
		utility.LandPosZ,
	).Scan(&utilityEventID)
	return utilityEventID, err
}

// CreateFlashEffect creates a new flash effect event.
func CreateFlashEffect(ctx context.Context, tx pgx.Tx, effect *models.FlashEffect) error {
	query := `
		INSERT INTO flash_effects (utility_event_id, flashed_player_steam_id64, blind_duration_ms)
		VALUES ($1, $2, $3);
	`
	_, err := tx.Exec(ctx, query, effect.UtilityEventID, effect.FlashedPlayerSteamID64, effect.BlindDurationMs)
	return err
}

// CreateDamageEvent creates a new damage event.
func CreateDamageEvent(ctx context.Context, tx pgx.Tx, damage *models.DamageEvent) error {
	query := `
		INSERT INTO damage_events (round_id, tick, attacker_steam_id64, victim_steam_id64, weapon_id, hitgroup, health_damage, armor_damage, is_fatal)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
	`
	_, err := tx.Exec(ctx, query,
		damage.RoundID,
		damage.Tick,
		damage.AttackerSteamID64,
		damage.VictimSteamID64,
		damage.WeaponID,
		damage.Hitgroup,
		damage.HealthDamage,
		damage.ArmorDamage,
		damage.IsFatal,
	)
	return err
}

// CreatePlayerSnapshot creates a new player snapshot record and returns its ID.
func CreatePlayerSnapshot(ctx context.Context, tx pgx.Tx, snapshot *models.PlayerSnapshot) (int64, error) {
	query := `
		INSERT INTO player_snapshots (
			match_id, round_id, tick, player_steam_id64, team,
			pos_x, pos_y, pos_z, view_angle_yaw, view_angle_pitch,
			health, armor, has_helmet, money, active_weapon_id,
			is_crouching, is_walking, trigger_event_type, trigger_event_id
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15, $16, $17, $18, $19
		) RETURNING id;
	`
	var snapshotID int64
	err := tx.QueryRow(ctx, query,
		snapshot.MatchID,
		snapshot.RoundID,
		snapshot.Tick,
		snapshot.PlayerSteamID64,
		snapshot.Team,
		snapshot.PosX,
		snapshot.PosY,
		snapshot.PosZ,
		snapshot.ViewAngleYaw,
		snapshot.ViewAnglePitch,
		snapshot.Health,
		snapshot.Armor,
		snapshot.HasHelmet,
		snapshot.Money,
		snapshot.ActiveWeaponID,
		snapshot.IsCrouching,
		snapshot.IsWalking,
		snapshot.TriggerEventType,
		snapshot.TriggerEventID,
	).Scan(&snapshotID)
	return snapshotID, err
}

// UpdateSnapshotTriggerID updates the trigger_event_id of a player snapshot.
func UpdateSnapshotTriggerID(ctx context.Context, tx pgx.Tx, snapshotID int64, triggerEventID int64) error {
	query := `
		UPDATE player_snapshots
		SET trigger_event_id = $1
		WHERE id = $2;
	`
	_, err := tx.Exec(ctx, query, triggerEventID, snapshotID)
	return err
}

// DeleteMatchByDemoPath deletes a match and all its related data by the demo file path.
// It also cleans up players who are no longer participating in any matches.
func DeleteMatchByDemoPath(ctx context.Context, conn *pgx.Conn, demoFilePath string) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx) // Rollback on error

	// 1. Find the match_id and the players who participated in it
	var matchID int64
	var playerSteamIDs []int64
	findMatchQuery := `SELECT id FROM matches WHERE demo_file_path = $1;`
	err = tx.QueryRow(ctx, findMatchQuery, demoFilePath).Scan(&matchID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("no match found with demo file path: %s", demoFilePath)
		}
		return fmt.Errorf("failed to find match by demo path: %w", err)
	}

	findPlayersQuery := `SELECT player_steam_id64 FROM match_participants WHERE match_id = $1;`
	rows, err := tx.Query(ctx, findPlayersQuery, matchID)
	if err != nil {
		return fmt.Errorf("failed to query match participants: %w", err)
	}
	for rows.Next() {
		var steamID int64
		if err := rows.Scan(&steamID); err != nil {
			rows.Close()
			return fmt.Errorf("failed to scan participant steam id: %w", err)
		}
		playerSteamIDs = append(playerSteamIDs, steamID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("error iterating over participants: %w", err)
	}

	// 2. Delete the match. ON DELETE CASCADE will handle related data in other tables.
	deleteMatchQuery := `DELETE FROM matches WHERE id = $1;`
	if _, err := tx.Exec(ctx, deleteMatchQuery, matchID); err != nil {
		return fmt.Errorf("failed to delete match: %w", err)
	}

	// 3. Check each player and delete them if they have no other matches
	for _, steamID := range playerSteamIDs {
		var count int
		checkPlayerMatchesQuery := `SELECT COUNT(*) FROM match_participants WHERE player_steam_id64 = $1;`
		err := tx.QueryRow(ctx, checkPlayerMatchesQuery, steamID).Scan(&count)
		if err != nil {
			return fmt.Errorf("failed to check other matches for player %d: %w", steamID, err)
		}

		if count == 0 {
			// This player is not in any other matches, so delete them from the players table.
			deletePlayerQuery := `DELETE FROM players WHERE steam_id64 = $1;`
			if _, err := tx.Exec(ctx, deletePlayerQuery, steamID); err != nil {
				return fmt.Errorf("failed to delete player %d: %w", steamID, err)
			}
		}
	}

	// 4. Commit the transaction
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
