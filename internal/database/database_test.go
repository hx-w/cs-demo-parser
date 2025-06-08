package database

import (
	"context"
	"cs2demoparser/internal/models"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

var testDB *pgx.Conn

const (
	testDemoFile1 = "test_match_1.dem"
	testDemoFile2 = "test_match_2.dem"
	player1SteamID = 76561197960265729 // Player in match 1 only
	player2SteamID = 76561197960265730 // Player in both matches
	player3SteamID = 76561197960265731 // Player in match 2 only
)

// TestMain sets up and tears down the test database.
func TestMain(m *testing.M) {
	ctx := context.Background()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Println("DATABASE_URL environment variable not set, skipping database tests.")
		os.Exit(0)
	}

	var err error
	testDB, err = NewConnection()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect to test database: %v\n", err)
		os.Exit(1)
	}
	defer testDB.Close(ctx)

	// Reset and initialize schema
	if err := setupTestSchema(ctx, testDB); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to set up test schema: %v\n", err)
		os.Exit(1)
	}

	// Run tests
	code := m.Run()

	os.Exit(code)
}

func setupTestSchema(ctx context.Context, db *pgx.Conn) error {
	resetSQL, err := os.ReadFile("../../scripts/sql/reset_schema.sql")
	if err != nil {
		return fmt.Errorf("failed to read reset_schema.sql: %w", err)
	}
	initSQL, err := os.ReadFile("../../scripts/sql/init_schema.sql")
	if err != nil {
		return fmt.Errorf("failed to read init_schema.sql: %w", err)
	}

	if _, err := db.Exec(ctx, string(resetSQL)); err != nil {
		return fmt.Errorf("failed to execute reset script: %w", err)
	}
	if _, err := db.Exec(ctx, string(initSQL)); err != nil {
		return fmt.Errorf("failed to execute init script: %w", err)
	}
	return RegisterCustomTypes(db)
}

func TestDeleteMatchByDemoPath(t *testing.T) {
	ctx := context.Background()

	// --- Setup: Insert test data ---
	tx, err := testDB.Begin(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback(ctx)

	// Create players
	players := []*models.Player{
		{SteamID64: player1SteamID, Name: "Player1", LastSeenAt: time.Now()},
		{SteamID64: player2SteamID, Name: "Player2", LastSeenAt: time.Now()},
		{SteamID64: player3SteamID, Name: "Player3", LastSeenAt: time.Now()},
	}
	for _, p := range players {
		if err := CreateOrUpdatePlayer(ctx, tx, p); err != nil {
			t.Fatalf("Failed to create player %d: %v", p.SteamID64, err)
		}
	}

	// Create matches
	match1ID, err := CreateMatch(ctx, tx, &models.Match{DemoFilePath: testDemoFile1, MapName: "de_dust2", TickRate: 128, DurationTicks: 1000, ParserVersion: "1.0"})
	if err != nil {
		t.Fatalf("Failed to create match 1: %v", err)
	}
	match2ID, err := CreateMatch(ctx, tx, &models.Match{DemoFilePath: testDemoFile2, MapName: "de_mirage", TickRate: 128, DurationTicks: 1000, ParserVersion: "1.0"})
	if err != nil {
		t.Fatalf("Failed to create match 2: %v", err)
	}

	// Create participants
	// Match 1: Player 1 and Player 2
	if err := CreateMatchParticipant(ctx, tx, &models.MatchParticipant{MatchID: match1ID, PlayerSteamID64: player1SteamID, InitialTeam: "Terrorists"}); err != nil {
		t.Fatalf("Failed to create participant for match 1 / player 1: %v", err)
	}
	if err := CreateMatchParticipant(ctx, tx, &models.MatchParticipant{MatchID: match1ID, PlayerSteamID64: player2SteamID, InitialTeam: "CounterTerrorists"}); err != nil {
		t.Fatalf("Failed to create participant for match 1 / player 2: %v", err)
	}
	// Match 2: Player 2 and Player 3
	if err := CreateMatchParticipant(ctx, tx, &models.MatchParticipant{MatchID: match2ID, PlayerSteamID64: player2SteamID, InitialTeam: "Terrorists"}); err != nil {
		t.Fatalf("Failed to create participant for match 2 / player 2: %v", err)
	}
	if err := CreateMatchParticipant(ctx, tx, &models.MatchParticipant{MatchID: match2ID, PlayerSteamID64: player3SteamID, InitialTeam: "CounterTerrorists"}); err != nil {
		t.Fatalf("Failed to create participant for match 2 / player 3: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Failed to commit setup data: %v", err)
	}

	// --- Test: Delete Match 1 ---
	err = DeleteMatchByDemoPath(ctx, testDB, testDemoFile1)
	if err != nil {
		t.Fatalf("DeleteMatchByDemoPath for match 1 failed: %v", err)
	}

	// --- Assertions for Match 1 deletion ---
	// 1. Match 1 should be deleted
	var count int
	err = testDB.QueryRow(ctx, "SELECT COUNT(*) FROM matches WHERE demo_file_path = $1", testDemoFile1).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query for match 1 after deletion: %v", err)
	}
	if count != 0 {
		t.Errorf("Expected match 1 to be deleted, but it still exists.")
	}

	// 2. Player 1 (only in match 1) should be deleted
	err = testDB.QueryRow(ctx, "SELECT COUNT(*) FROM players WHERE steam_id64 = $1", player1SteamID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query for player 1 after deletion: %v", err)
	}
	if count != 0 {
		t.Errorf("Expected player 1 to be deleted, but they still exist.")
	}

	// 3. Player 2 (in both matches) should NOT be deleted
	err = testDB.QueryRow(ctx, "SELECT COUNT(*) FROM players WHERE steam_id64 = $1", player2SteamID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query for player 2 after deletion: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected player 2 to still exist, but they were deleted.")
	}

	// 4. Player 3 (only in match 2) should NOT be deleted
	err = testDB.QueryRow(ctx, "SELECT COUNT(*) FROM players WHERE steam_id64 = $1", player3SteamID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query for player 3 after deletion: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected player 3 to still exist, but they were deleted.")
	}

	// 5. Match 2 should still exist
	err = testDB.QueryRow(ctx, "SELECT COUNT(*) FROM matches WHERE demo_file_path = $1", testDemoFile2).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query for match 2 after deletion of match 1: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected match 2 to still exist, but it was deleted.")
	}

	// --- Cleanup: Delete Match 2 and verify final state ---
	err = DeleteMatchByDemoPath(ctx, testDB, testDemoFile2)
	if err != nil {
		t.Fatalf("DeleteMatchByDemoPath for match 2 failed: %v", err)
	}

	// Assert that Player 2 and Player 3 are now deleted
	for _, steamID := range []int64{player2SteamID, player3SteamID} {
		err = testDB.QueryRow(ctx, "SELECT COUNT(*) FROM players WHERE steam_id64 = $1", steamID).Scan(&count)
		if err != nil {
			t.Fatalf("Failed to query for player %d during cleanup check: %v", steamID, err)
		}
		if count != 0 {
			t.Errorf("Expected player %d to be deleted after their last match was removed, but they still exist.", steamID)
		}
	}
}
