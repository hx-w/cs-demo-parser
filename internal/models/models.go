package models

import (
	"time"

	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/events"
)

// Enum types matching PostgreSQL ENUMs
type Team string

const (
	TeamTerrorists      Team = "Terrorists"
	TeamCT              Team = "CounterTerrorists"
	TeamSpectator       Team = "Spectator"
	TeamUnassigned      Team = "Unassigned"
)

type WeaponClass string

const (
	WC_Pistol       WeaponClass = "Pistol"
	WC_SMG          WeaponClass = "SMG"
	WC_Rifle        WeaponClass = "Rifle"
	WC_SniperRifle  WeaponClass = "SniperRifle"
	WC_Heavy        WeaponClass = "Heavy"
	WC_Grenade      WeaponClass = "Grenade"
	WC_Knife        WeaponClass = "Knife"
	WC_C4           WeaponClass = "C4"
	WC_Equipment    WeaponClass = "Equipment"
	WC_Unknown      WeaponClass = "Unknown"
)

type BombEventType string

const (
	BET_PlantBegin BombEventType = "PlantBegin"
	BET_Planted    BombEventType = "Planted"
	BET_DefuseStart BombEventType = "DefuseStart"
	BET_Defused    BombEventType = "Defused"
	BET_Exploded   BombEventType = "Exploded"
)

type RoundEndReason string

const (
	RER_TargetBombed            RoundEndReason = "TargetBombed"
	RER_CTsWin                  RoundEndReason = "CTsWin"
	RER_TerroristsWin           RoundEndReason = "TerroristsWin"
	RER_TargetSaved             RoundEndReason = "TargetSaved"
	RER_AllTerroristsEliminated RoundEndReason = "AllTerroristsEliminated"
	RER_AllCTsEliminated        RoundEndReason = "AllCTsEliminated"
	RER_BombDefused             RoundEndReason = "BombDefused"
	RER_RoundDraw               RoundEndReason = "RoundDraw"
)

type HitGroup string

const (
	HG_Generic HitGroup = "Generic"
	HG_Head    HitGroup = "Head"
	HG_Chest   HitGroup = "Chest"
	HG_Stomach HitGroup = "Stomach"
	HG_LeftArm HitGroup = "LeftArm"
	HG_RightArm HitGroup = "RightArm"
	HG_LeftLeg HitGroup = "LeftLeg"
	HG_RightLeg HitGroup = "RightLeg"
	HG_Gear    HitGroup = "Gear"
	HG_Neck    HitGroup = "Neck"
)

// Match represents a single CS2 match
type Match struct {
	ID             int64     `db:"id"`
	DemoFilePath   string    `db:"demo_file_path"`
	MapName        string    `db:"map_name"`
	TickRate       int       `db:"tick_rate"`
	DurationTicks  int       `db:"duration_ticks"`
	ParserVersion  string    `db:"parser_version"`
	ParsedAt       time.Time `db:"parsed_at"`
}

// Player represents a unique player
type Player struct {
	SteamID64  uint64    `db:"steam_id64"`
	Name       string    `db:"name"`
	CreatedAt  time.Time `db:"created_at"`
	LastSeenAt time.Time `db:"last_seen_at"`
}

// MatchParticipant links a player to a match
type MatchParticipant struct {
	ID              int64  `db:"id"`
	MatchID         int64  `db:"match_id"`
	PlayerSteamID64 uint64 `db:"player_steam_id64"`
	InitialTeam     string `db:"initial_team"`
}

// Round represents a single round in a match
type Round struct {
	ID           int64  `db:"id"`
	MatchID      int64  `db:"match_id"`
	RoundNumber  int    `db:"round_number"`
	StartTick    int    `db:"start_tick"`
	EndTick      int    `db:"end_tick"`
	WinnerTeam   string `db:"winner_team"`
	EndReason    string `db:"end_reason"`
}

// KillEvent represents a kill event
type KillEvent struct {
	ID                int64   `db:"id"`
	RoundID           int64   `db:"round_id"`
	Tick              int     `db:"tick"`
	AttackerSteamID64 *uint64 `db:"attacker_steam_id64"`
	AttackerTeam      string  `db:"attacker_team"`
	VictimSteamID64   uint64  `db:"victim_steam_id64"`
	VictimTeam        string  `db:"victim_team"`
	AssisterSteamID64 *uint64 `db:"assister_steam_id64"`
	WeaponID          int    `db:"weapon_id"`
	IsHeadshot        bool   `db:"is_headshot"`
	IsWallbang        bool   `db:"is_wallbang"`
	IsEntryKill       bool   `db:"is_entry_kill"`
	IsTradeKill       bool   `db:"is_trade_kill"`
}

// DamageEvent represents a damage event
type DamageEvent struct {
	ID                int64    `db:"id"`
	RoundID           int64    `db:"round_id"`
	Tick              int      `db:"tick"`
	AttackerSteamID64 *uint64  `db:"attacker_steam_id64"`
	VictimSteamID64   uint64   `db:"victim_steam_id64"`
	WeaponID          int      `db:"weapon_id"`
	Hitgroup          string   `db:"hitgroup"`
	HealthDamage      int      `db:"health_damage"`
	ArmorDamage       int     `db:"armor_damage"`
	IsFatal           bool    `db:"is_fatal"`
}

// UtilityEvent represents a utility grenade throw
type UtilityEvent struct {
	ID                int64   `db:"id"`
	RoundID           int64   `db:"round_id"`
	Tick              int     `db:"tick"`
	ThrowerSteamID64  uint64  `db:"thrower_steam_id64"`
	ThrowerSnapshotID *int64  `db:"thrower_snapshot_id"`
	UtilityID         int     `db:"utility_id"`
	ThrowPosX         float32 `db:"throw_pos_x"`
	ThrowPosY        float32 `db:"throw_pos_y"`
	ThrowPosZ        float32 `db:"throw_pos_z"`
	LandPosX         float32 `db:"land_pos_x"`
	LandPosY         float32 `db:"land_pos_y"`
	LandPosZ         float32 `db:"land_pos_z"`
}

// FlashEffect represents the effect of a flashbang on a player
type FlashEffect struct {
	ID                    int64  `db:"id"`
	UtilityEventID        int64  `db:"utility_event_id"`
	FlashedPlayerSteamID64 uint64 `db:"flashed_player_steam_id64"`
	BlindDurationMs       int    `db:"blind_duration_ms"`
}

// FireEffect represents a fire grenade effect (Molotov/Incendiary)
type FireEffect struct {
	ID             int64   `db:"id"`
	UtilityEventID int64   `db:"utility_event_id"`
	StartTick      int     `db:"start_tick"`
	EndTick        int     `db:"end_tick"`
	CenterX        float32 `db:"center_x"`
	CenterY        float32 `db:"center_y"`
	CenterZ        float32 `db:"center_z"`
	Radius         float32 `db:"radius"`
}

// SmokeEffect represents a smoke grenade effect
type SmokeEffect struct {
	ID             int64   `db:"id"`
	UtilityEventID int64   `db:"utility_event_id"`
	StartTick      int     `db:"start_tick"`
	EndTick        int     `db:"end_tick"`
	PosX           float32 `db:"pos_x"`
	PosY           float32 `db:"pos_y"`
	PosZ           float32 `db:"pos_z"`
}

// BombEvent represents a bomb-related event
type BombEvent struct {
	ID              int64   `db:"id"`
	RoundID         int64   `db:"round_id"`
	Tick            int     `db:"tick"`
	PlayerSteamID64 *uint64 `db:"player_steam_id64"`
	EventType       string  `db:"event_type"`
	Site            string  `db:"site"`
}

// PlayerSnapshot represents a player's state at a specific tick
type PlayerSnapshot struct {
	ID              int64   `db:"id"`
	MatchID         int64   `db:"match_id"`
	RoundID         int64   `db:"round_id"`
	Tick            int     `db:"tick"`
	PlayerSteamID64 uint64  `db:"player_steam_id64"`
	Team            Team    `db:"team"`
	PosX            float32 `db:"pos_x"`
	PosY            float32 `db:"pos_y"`
	PosZ            float32 `db:"pos_z"`
	ViewAngleYaw    float32 `db:"view_angle_yaw"`
	ViewAnglePitch  float32 `db:"view_angle_pitch"`
	Health          int16   `db:"health"`
	Armor           int16   `db:"armor"`
	HasHelmet       bool    `db:"has_helmet"`
	Money           int     `db:"money"`
	ActiveWeaponID  *int    `db:"active_weapon_id"`
	IsCrouching     bool    `db:"is_crouching"`
	IsWalking       bool    `db:"is_walking"`
	TriggerEventType string `db:"trigger_event_type"`
	TriggerEventID  *int64  `db:"trigger_event_id"`
}

// HitgroupToString converts demoinfocs.events.HitGroup to a string that matches the ENUM.
func HitgroupToString(hg events.HitGroup) string {
	switch hg {
	case events.HitGroupHead:
		return string(HG_Head)
	case events.HitGroupChest:
		return string(HG_Chest)
	case events.HitGroupStomach:
		return string(HG_Stomach)
	case events.HitGroupLeftArm:
		return string(HG_LeftArm)
	case events.HitGroupRightArm:
		return string(HG_RightArm)
	case events.HitGroupLeftLeg:
		return string(HG_LeftLeg)
	case events.HitGroupRightLeg:
		return string(HG_RightLeg)
	case events.HitGroupGear:
		return string(HG_Gear)
	case events.HitGroupNeck:
		return string(HG_Neck)
	default:
		return string(HG_Generic)
	}
}
