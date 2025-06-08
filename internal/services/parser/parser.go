package parser

import (
	"context"
	"cs2demoparser/internal/database"
	"cs2demoparser/internal/models"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/events"
)

const parserVersion = "0.1.0"

// Parser holds the parsing-related state.
type Parser struct {
	db                 *pgx.Conn
	tx                 pgx.Tx
	demoPath           string
	matchID            int64
	matchInitialized   bool
	currentRound       *models.Round
	currentRoundNumber int
	lastSnapshotTick   int
	// Caches for linking events
	utilityEventsCache map[int]int64    // Caches utility_events.id by entityID of the projectile
	flashThrowerCache  map[uint64]int64 // Caches the last utility_event_id for a flash thrown by a player
	fireThrowerCache   map[uint64]int64 // Caches the last utility_event_id for a fire grenade thrown by a player
	smokeThrowerCache  map[uint64]int64 // Caches the last utility_event_id for a smoke grenade thrown by a player
	activeFireGrenades map[int]int64    // Caches fire_effects.id by the fire entity's ID
	activeSmokes       map[int]int64    // Caches smoke_effects.id by the smoke entity's ID
	validWeaponIDs     map[int]struct{} // Cache of weapon IDs from static_weapons
}

// NewParser creates a new Parser.
func NewParser(db *pgx.Conn) *Parser {
	return &Parser{
		db:                 db,
		utilityEventsCache: make(map[int]int64),
		flashThrowerCache:  make(map[uint64]int64),
		fireThrowerCache:   make(map[uint64]int64),
		smokeThrowerCache:  make(map[uint64]int64),
		activeFireGrenades: make(map[int]int64),
		activeSmokes:       make(map[int]int64),
		validWeaponIDs:     make(map[int]struct{}),
	}
}

// Parse opens and parses a demo file, writing the data to the database.
func (p *Parser) Parse(demoPath string) (err error) {
	f, err := os.Open(demoPath)
	if err != nil {
		return fmt.Errorf("failed to open demo file: %w", err)
	}
	defer f.Close()

	// Start a transaction
	p.tx, err = p.db.Begin(context.Background())
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	// Defer a rollback, which will be ignored if we commit successfully.
	defer p.tx.Rollback(context.Background())

	fmt.Println("Initializing parser...")
	p.demoPath = demoPath // Store demo path in the parser

	cfg := demoinfocs.DefaultParserConfig
	cfg.MsgQueueBufferSize = 10000

	dp := demoinfocs.NewParserWithConfig(f, cfg)
	defer dp.Close()

	// Register handlers
	p.registerHandlers(dp)

	// Parse the demo
	fmt.Println("Parsing demo file...")
	err = dp.ParseToEnd()
	if err != nil {
		return fmt.Errorf("failed to parse demo: %w", err)
	}
	fmt.Println("Demo parsing finished.")

	// Commit the transaction
	if err = p.tx.Commit(context.Background()); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	fmt.Println("Parsing finished successfully and transaction committed.")
	return nil
}

func (p *Parser) registerHandlers(dp demoinfocs.Parser) {
	dp.RegisterEventHandler(func(e events.MatchStart) { p.initializeMatch(dp) })
	dp.RegisterEventHandler(func(e events.RoundStart) { p.handleRoundStart(e, dp) })
	dp.RegisterEventHandler(func(e events.RoundEnd) { p.handleRoundEnd(e, dp) })
	dp.RegisterEventHandler(func(e events.Kill) { p.handleKill(e, dp) })
	dp.RegisterEventHandler(func(e events.PlayerHurt) { p.handleDamage(e, dp) })
	dp.RegisterEventHandler(func(e events.GrenadeProjectileThrow) { p.handleGrenadeThrow(e, dp) })
	dp.RegisterEventHandler(func(e events.GrenadeProjectileDestroy) { p.handleGrenadeDestroy(e, dp) })
	dp.RegisterEventHandler(func(e events.PlayerFlashed) { p.handlePlayerFlashed(e, dp) })
	dp.RegisterEventHandler(func(e events.InfernoStart) { p.handleFireGrenadeStart(e, dp) })
	dp.RegisterEventHandler(func(e events.InfernoExpired) { p.handleFireGrenadeExpired(e, dp) })
	dp.RegisterEventHandler(func(e events.SmokeStart) { p.handleSmokeStart(e, dp) })
	dp.RegisterEventHandler(func(e events.SmokeExpired) { p.handleSmokeExpired(e, dp) })
	dp.RegisterEventHandler(func(e events.BombPlantBegin) { p.handleBombEvent(e, dp) })
	dp.RegisterEventHandler(func(e events.BombPlanted) { p.handleBombEvent(e, dp) })
	dp.RegisterEventHandler(func(e events.BombDefuseStart) { p.handleBombEvent(e, dp) })
	dp.RegisterEventHandler(func(e events.BombDefused) { p.handleBombEvent(e, dp) })
	dp.RegisterEventHandler(func(e events.BombExplode) { p.handleBombEvent(e, dp) })
	dp.RegisterEventHandler(func(e events.FrameDone) { p.handleFrameDone(dp) })
}

func (p *Parser) initializeMatch(dp demoinfocs.Parser) {
	// Prevent re-initialization
	if p.matchInitialized {
		return
	}
	p.matchInitialized = true
	header := dp.Header()
	match := &models.Match{
		DemoFilePath:  p.demoPath,
		MapName:       header.MapName,
		TickRate:      int(dp.TickRate()),
		DurationTicks: header.PlaybackTicks,
		ParserVersion: parserVersion,
		ParsedAt:      time.Now(),
	}

	matchID, err := database.CreateMatch(context.Background(), p.tx, match)
	if err != nil {
		// This is a fatal error for the parsing, maybe log and stop?
		// For now, we'll just print it.
		fmt.Fprintf(os.Stderr, "Failed to create match: %v\n", err)
		// In a real app, you might want to cancel the whole parsing process.
		return
	}
	p.matchID = matchID
	fmt.Printf("Match on map '%s' initialized (ID: %d).\n", header.MapName, p.matchID)

	// Pre-load valid weapon IDs from the database to prevent foreign key violations.
	weaponIDs, err := database.GetStaticWeaponIDs(context.Background(), p.tx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load static weapon IDs: %v\n", err)
		// This is a fatal error, we can't safely create snapshots.
		return
	}
	for _, id := range weaponIDs {
		p.validWeaponIDs[id] = struct{}{}
	}

	for _, participant := range dp.GameState().Participants().All() {
		if participant.SteamID64 == 0 {
			continue
		}
		player := &models.Player{
			SteamID64: participant.SteamID64,
			Name:      participant.Name,
		}
		err := database.CreateOrUpdatePlayer(context.Background(), p.tx, player)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create/update player %d: %v\n", player.SteamID64, err)
			continue
		}

		matchParticipant := &models.MatchParticipant{
			MatchID:         p.matchID,
			PlayerSteamID64: player.SteamID64,
			InitialTeam:     database.TeamToString(participant.Team),
		}
		err = database.CreateMatchParticipant(context.Background(), p.tx, matchParticipant)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create match participant for player %d: %v\n", player.SteamID64, err)
		}
	}
}

func (p *Parser) handleRoundStart(e events.RoundStart, dp demoinfocs.Parser) {
	if !p.matchInitialized {
		// MatchStart event might not have been fired yet for some demos.
		// We'll initialize the match here as a fallback.
		p.initializeMatch(dp)
		if !p.matchInitialized {
			// If it still fails, we can't proceed with this round.
			fmt.Fprintln(os.Stderr, "Error: Failed to initialize match from RoundStart. Skipping round.")
			return
		}
	}
	// The original code was printing this, which is very verbose.
	// Let's comment it out for cleaner output unless debugging.
	// fmt.Printf("Handling Round Start for round %d. Current Match ID: %d\n", p.currentRoundNumber+1, p.matchID)
	p.currentRoundNumber++
	round := &models.Round{
		MatchID:     p.matchID,
		RoundNumber: p.currentRoundNumber,
		StartTick:   dp.GameState().IngameTick(),
	}
	roundID, err := database.CreateRound(context.Background(), p.tx, round)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create round %d: %v\n", p.currentRoundNumber, err)
		p.currentRound = nil // Ensure we don't process events for a round that failed to be created
		return
	}
	round.ID = roundID
	p.currentRound = round

	gs := dp.GameState()
	tScore := gs.TeamTerrorists().Score()
	ctScore := gs.TeamCounterTerrorists().Score()
	fmt.Printf("--- Round %d Started (Score: T %d / CT %d) ---\n", p.currentRound.RoundNumber, tScore, ctScore)
}

func (p *Parser) handleRoundEnd(e events.RoundEnd, dp demoinfocs.Parser) {
	if p.currentRound == nil {
		return
	}
	p.currentRound.EndTick = dp.GameState().IngameTick()
	p.currentRound.WinnerTeam = database.TeamToString(e.Winner)
	p.currentRound.EndReason = database.RoundEndReasonToString(e.Reason)

	err := database.UpdateRound(context.Background(), p.tx, p.currentRound)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to update round %d: %v\n", p.currentRound.RoundNumber, err)
	}

	gs := dp.GameState()
	tScore := gs.TeamTerrorists().Score()
	ctScore := gs.TeamCounterTerrorists().Score()
	// Use the helper functions for readable enum output
	winnerStr := database.TeamToString(e.Winner)
	reasonStr := database.RoundEndReasonToString(e.Reason)
	fmt.Printf("--- Round %d Ended (Winner: %s, Reason: %s) --- (Score: T %d / CT %d)\n", p.currentRound.RoundNumber, winnerStr, reasonStr, tScore, ctScore)
}

func (p *Parser) handleKill(e events.Kill, dp demoinfocs.Parser) {
	if p.currentRound == nil {
		return
	}
	// This can be very verbose, so let's keep it commented unless needed.
	// fmt.Printf("[DEBUG] Handling Kill event at tick %d\n", dp.GameState().IngameTick())

	var attackerSteamID, assisterSteamID uint64
	var attackerTeam string
	if e.Killer != nil {
		attackerSteamID = e.Killer.SteamID64
		attackerTeam = database.TeamToString(e.Killer.Team)
	}
	if e.Assister != nil {
		assisterSteamID = e.Assister.SteamID64
	}

	kill := &models.KillEvent{
		RoundID:           p.currentRound.ID,
		Tick:              dp.GameState().IngameTick(),
		AttackerSteamID64: &attackerSteamID,
		AttackerTeam:      attackerTeam,
		VictimSteamID64:   e.Victim.SteamID64,
		VictimTeam:        database.TeamToString(e.Victim.Team),
		AssisterSteamID64: &assisterSteamID,
		WeaponID:          int(e.Weapon.Type),
		IsHeadshot:        e.IsHeadshot,
		IsWallbang:        e.IsWallBang(),
		// TODO: Implement logic for IsEntryKill and IsTradeKill
	}

	// Handle null pointers for attacker/assister
	if e.Killer == nil {
		kill.AttackerSteamID64 = nil
	}
	if e.Assister == nil {
		kill.AssisterSteamID64 = nil
	}

	killID, err := database.CreateKillEvent(context.Background(), p.tx, kill)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create kill event: %v\n", err)
		return // Don't create snapshots if the event failed to be created
	}

	// Create snapshots for the event
	if e.Killer != nil {
		_, err = p.createPlayerSnapshot(dp, e.Killer, "KillAttacker", &killID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create killer snapshot: %v\n", err)
		}
	}
	if e.Victim != nil {
		_, err = p.createPlayerSnapshot(dp, e.Victim, "KillVictim", &killID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create victim snapshot: %v\n", err)
		}
	}
}

func (p *Parser) handleDamage(e events.PlayerHurt, dp demoinfocs.Parser) {
	if p.currentRound == nil || e.Player == nil {
		return
	}
	// This is extremely verbose, so let's keep it commented.
	// fmt.Printf("[DEBUG] Handling Damage event at tick %d\n", dp.GameState().IngameTick())

	var attackerSteamID uint64
	if e.Attacker != nil {
		attackerSteamID = e.Attacker.SteamID64
	}

	damageEvent := &models.DamageEvent{
		RoundID:           p.currentRound.ID,
		Tick:              dp.GameState().IngameTick(),
		AttackerSteamID64: &attackerSteamID,
		VictimSteamID64:   e.Player.SteamID64,
		WeaponID:          int(e.Weapon.Type),
		Hitgroup:          models.HitgroupToString(e.HitGroup),
		HealthDamage:      e.HealthDamage,
		ArmorDamage:       e.ArmorDamage,
		IsFatal:           e.Health <= 0,
	}

	if e.Attacker == nil {
		damageEvent.AttackerSteamID64 = nil
	}

	err := database.CreateDamageEvent(context.Background(), p.tx, damageEvent)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create damage event: %v\n", err)
	}
}

func (p *Parser) handleGrenadeThrow(e events.GrenadeProjectileThrow, dp demoinfocs.Parser) {
	if p.currentRound == nil || e.Projectile.Thrower == nil {
		return
	}

	// First, create the snapshot for the thrower to get its ID.
	snapshotID, err := p.createPlayerSnapshot(dp, e.Projectile.Thrower, "UtilityThrow", nil) // No trigger event yet
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create snapshot for grenade throw: %v\n", err)
		// Continue without a snapshot if it fails
	}

	throwPos := e.Projectile.Position()
	utilityEvent := &models.UtilityEvent{
		RoundID:           p.currentRound.ID,
		Tick:              dp.GameState().IngameTick(),
		ThrowerSteamID64:  e.Projectile.Thrower.SteamID64,
		ThrowerSnapshotID: &snapshotID,
		UtilityID:         int(e.Projectile.WeaponInstance.Type),
		ThrowPosX:         float32(throwPos.X),
		ThrowPosY:         float32(throwPos.Y),
		ThrowPosZ:         float32(throwPos.Z),
	}

	utilityEventID, err := database.CreateUtilityEvent(context.Background(), p.tx, utilityEvent)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create utility event: %v\n", err)
		return
	}

	// Now that we have the utility event ID, we can update the snapshot that triggered it.
	if snapshotID > 0 {
		err = database.UpdateSnapshotTriggerID(context.Background(), p.tx, snapshotID, utilityEventID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to update snapshot trigger ID for utility event: %v\n", err)
		}
	}

	// Cache the event ID using the projectile's entity ID for later association
	p.utilityEventsCache[e.Projectile.Entity.ID()] = utilityEventID

	// If it's a flashbang, also cache it by thrower for later lookup from PlayerFlashed events
	switch e.Projectile.WeaponInstance.Type {
	case common.EqFlash:
		p.flashThrowerCache[e.Projectile.Thrower.SteamID64] = utilityEventID
	case common.EqMolotov, common.EqIncendiary:
		p.fireThrowerCache[e.Projectile.Thrower.SteamID64] = utilityEventID
	case common.EqSmoke:
		p.smokeThrowerCache[e.Projectile.Thrower.SteamID64] = utilityEventID
	}
}

func (p *Parser) handleGrenadeDestroy(e events.GrenadeProjectileDestroy, dp demoinfocs.Parser) {
	// Find the original utility event from the cache
	utilityEventID, ok := p.utilityEventsCache[e.Projectile.Entity.ID()]
	if !ok {
		return // We don't have the throw event for this projectile.
	}

	// Update the landing position
	landPos := e.Projectile.Position()
	err := database.UpdateUtilityEventLandPos(context.Background(), p.tx, utilityEventID, float32(landPos.X), float32(landPos.Y), float32(landPos.Z))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to update utility event land position for event %d: %v\n", utilityEventID, err)
	}
}

func (p *Parser) handlePlayerFlashed(e events.PlayerFlashed, dp demoinfocs.Parser) {
	if p.currentRound == nil || e.Player == nil || e.Attacker == nil {
		return
	}

	// Find the utility event ID from our simplified cache.
	// This assumes the flash effect is caused by the last flash thrown by the attacker.
	utilityEventID, ok := p.flashThrowerCache[e.Attacker.SteamID64]
	if !ok {
		// We don't have a flashbang throw event from this attacker cached.
		// This could happen if the flash was thrown in a previous round and is still active.
		return
	}

	// The FlashDuration is not directly available in the event.
	// We'd need to calculate it based on game state or other events, which is complex.
	// For now, we'll insert a placeholder value if the schema requires it, or skip.
	// The schema has `blind_duration_ms` as NOT NULL. This is a problem.
	// Let's check the event `e` fields. `e.FlashDuration()` exists!

	flashEffect := &models.FlashEffect{
		UtilityEventID:         utilityEventID,
		FlashedPlayerSteamID64: e.Player.SteamID64,
		BlindDurationMs:        int(e.FlashDuration().Milliseconds()),
	}

	err := database.CreateFlashEffect(context.Background(), p.tx, flashEffect)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create flash effect: %v\n", err)
	}
}
func (p *Parser) handleFireGrenadeStart(e events.InfernoStart, dp demoinfocs.Parser) {
	if p.currentRound == nil || e.Inferno.Thrower() == nil {
		return
	}
	utilityEventID, ok := p.fireThrowerCache[e.Inferno.Thrower().SteamID64]
	if !ok {
		return
	}

	pos := e.Inferno.Entity.Position()
	fireEffect := &models.FireEffect{
		UtilityEventID: utilityEventID,
		StartTick:      dp.GameState().IngameTick(),
		CenterX:        float32(pos.X),
		CenterY:        float32(pos.Y),
		CenterZ:        float32(pos.Z),
		Radius:         144, // Approximate radius, not directly available in event
	}

	effectID, err := database.CreateFireEffect(context.Background(), p.tx, fireEffect)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create fire effect: %v\n", err)
		return
	}
	p.activeFireGrenades[e.Inferno.Entity.ID()] = effectID
}

func (p *Parser) handleFireGrenadeExpired(e events.InfernoExpired, dp demoinfocs.Parser) {
	effectID, ok := p.activeFireGrenades[e.Inferno.Entity.ID()]
	if !ok {
		return
	}

	err := database.UpdateFireEffectEndTick(context.Background(), p.tx, effectID, dp.GameState().IngameTick())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to update fire effect end tick: %v\n", err)
	}
	delete(p.activeFireGrenades, e.Inferno.Entity.ID())
}

func (p *Parser) handleSmokeStart(e events.SmokeStart, dp demoinfocs.Parser) {
	if p.currentRound == nil || e.Thrower == nil {
		return
	}
	utilityEventID, ok := p.smokeThrowerCache[e.Thrower.SteamID64]
	if !ok {
		return
	}

	smokeEffect := &models.SmokeEffect{
		UtilityEventID: utilityEventID,
		StartTick:      dp.GameState().IngameTick(),
		PosX:           float32(e.Position.X),
		PosY:           float32(e.Position.Y),
		PosZ:           float32(e.Position.Z),
	}

	effectID, err := database.CreateSmokeEffect(context.Background(), p.tx, smokeEffect)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create smoke effect: %v\n", err)
		return
	}
	p.activeSmokes[e.GrenadeEntityID] = effectID
}

func (p *Parser) handleSmokeExpired(e events.SmokeExpired, dp demoinfocs.Parser) {
	effectID, ok := p.activeSmokes[e.GrenadeEntityID]
	if !ok {
		return
	}

	err := database.UpdateSmokeEffectEndTick(context.Background(), p.tx, effectID, dp.GameState().IngameTick())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to update smoke effect end tick: %v\n", err)
	}
	delete(p.activeSmokes, e.GrenadeEntityID)
}
func (p *Parser) handleBombEvent(e interface{}, dp demoinfocs.Parser) {
	if p.currentRound == nil {
		return
	}

	var player *common.Player
	var eventType string
	var site string

	switch ev := e.(type) {
	case events.BombPlantBegin:
		player = ev.Player
		eventType = string(models.BET_PlantBegin)
		site = siteByteToString(rune(ev.Site))
	case events.BombPlanted:
		player = ev.Player
		eventType = string(models.BET_Planted)
		site = siteByteToString(rune(ev.Site))
	case events.BombDefuseStart:
		player = ev.Player
		eventType = string(models.BET_DefuseStart)
	case events.BombDefused:
		player = ev.Player
		eventType = string(models.BET_Defused)
		site = siteByteToString(rune(ev.Site))
	case events.BombExplode:
		eventType = string(models.BET_Exploded)
		site = siteByteToString(rune(ev.Site))
	default:
		// Not a bomb event we are interested in
		return
	}

	var playerSteamID *uint64
	if player != nil {
		id := player.SteamID64
		playerSteamID = &id
	}

	bombEvent := &models.BombEvent{
		RoundID:         p.currentRound.ID,
		Tick:            dp.GameState().IngameTick(),
		PlayerSteamID64: playerSteamID,
		EventType:       eventType,
		Site:            site,
	}

	eventID, err := database.CreateBombEvent(context.Background(), p.tx, bombEvent)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create bomb event: %v\n", err)
		return
	}

	// Create a snapshot for the player involved in the bomb event
	if player != nil {
		p.createPlayerSnapshot(dp, player, eventType, &eventID)
	}
}

func siteByteToString(site rune) string {
	switch site {
	case 'A':
		return "A"
	case 'B':
		return "B"
	default:
		return ""
	}
}

// handleFrameDone is called for every tick, used for periodic snapshots.
func (p *Parser) handleFrameDone(dp demoinfocs.Parser) {
	// FIXME: Periodic snapshots are currently disabled due to performance issues.
	// This feature generates a very large number of database writes and causes the parser to hang.
	// A more efficient batching mechanism is needed to re-enable this.
	/*
		gs := dp.GameState()
		if p.currentRound == nil || gs.IsWarmupPeriod() {
			return
		}

		currentTick := gs.IngameTick()
		tickRate := int(dp.TickRate())
		// Create a snapshot every 10 seconds
		if currentTick > p.lastSnapshotTick+(tickRate*10) {
			p.lastSnapshotTick = currentTick

			for _, player := range gs.Participants().Playing() {
				p.createPlayerSnapshot(dp, player, "Periodic", nil)
			}
		}
	*/
}

// createPlayerSnapshot creates and stores a snapshot of a player's state.
func (p *Parser) createPlayerSnapshot(dp demoinfocs.Parser, player *common.Player, triggerType string, triggerID *int64) (int64, error) {
	if player == nil || player.SteamID64 == 0 {
		return 0, fmt.Errorf("invalid player provided for snapshot")
	}

	var activeWeaponID *int
	if player.ActiveWeapon() != nil {
		id := int(player.ActiveWeapon().Type)
		// Check if the weapon ID is in our list of valid weapons from the DB
		if _, ok := p.validWeaponIDs[id]; ok {
			activeWeaponID = &id
		}
		// If not ok, activeWeaponID remains nil, satisfying the foreign key constraint.
	}

	snapshot := &models.PlayerSnapshot{
		MatchID:          p.matchID,
		RoundID:          p.currentRound.ID,
		Tick:             dp.GameState().IngameTick(),
		PlayerSteamID64:  player.SteamID64,
		Team:             models.Team(database.TeamToString(player.Team)),
		PosX:             float32(player.Position().X),
		PosY:             float32(player.Position().Y),
		PosZ:             float32(player.Position().Z),
		ViewAngleYaw:     player.ViewDirectionX(),
		ViewAnglePitch:   player.ViewDirectionY(),
		Health:           int16(player.Health()),
		Armor:            int16(player.Armor()),
		HasHelmet:        player.HasHelmet(),
		Money:            player.Money(),
		ActiveWeaponID:   activeWeaponID, // This is now a pointer
		IsCrouching:      player.IsDucking(),
		IsWalking:        player.IsWalking(),
		TriggerEventType: triggerType,
		TriggerEventID:   triggerID,
	}

	snapshotID, err := database.CreatePlayerSnapshot(context.Background(), p.tx, snapshot)
	if err != nil {
		return 0, fmt.Errorf("failed to create player snapshot for player %d: %w", player.SteamID64, err)
	}
	return snapshotID, nil
}
