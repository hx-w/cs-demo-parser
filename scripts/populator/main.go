package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"cs2demoparser/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/common"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables from OS")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "Error: DATABASE_URL environment variable is not set.")
		os.Exit(1)
	}

	conn, err := pgx.Connect(context.Background(), dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Unable to connect to database: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close(context.Background())

	if err := database.RegisterCustomTypes(conn); err != nil {
		fmt.Fprintf(os.Stderr, "Unable to register custom types: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Connected to database. Populating static_weapons...")

	weaponMap := getWeaponClasses()
	allWeapons := getAllWeaponTypes()

	for _, wep := range allWeapons {
		class, ok := weaponMap[wep]
		if !ok {
			class = "Unknown"
		}

		// Note: Using Sprintf to bypass potential pgx enum type mapping issues in this specific script.
		// This is a pragmatic workaround for the populator.
		query := fmt.Sprintf(`INSERT INTO static_weapons (id, name, class) VALUES (%d, '%s', '%s') ON CONFLICT (id) DO NOTHING;`, int(wep), wep.String(), class)
		_, err := conn.Exec(context.Background(), query)
		if err != nil {
			// It's possible the error is due to the string quoting, let's try to handle the name separately
			query = `INSERT INTO static_weapons (id, name, class) VALUES ($1, $2, $3) ON CONFLICT (id) DO NOTHING;`
			_, err = conn.Exec(context.Background(), query, int(wep), wep.String(), class)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Failed to insert weapon %s: %v\n", wep.String(), err)
			}
		}
	}

	fmt.Println("static_weapons table populated successfully.")
}

func getAllWeaponTypes() []common.EquipmentType {
	return []common.EquipmentType{
		common.EqP2000, common.EqGlock, common.EqP250, common.EqDeagle, common.EqFiveSeven,
		common.EqDualBerettas, common.EqTec9, common.EqCZ, common.EqUSP, common.EqRevolver,
		common.EqMP7, common.EqMP9, common.EqBizon, common.EqMac10, common.EqUMP,
		common.EqP90, common.EqMP5, common.EqSawedOff, common.EqNova, common.EqMag7,
		common.EqXM1014, common.EqM249, common.EqNegev, common.EqGalil, common.EqFamas,
		common.EqAK47, common.EqM4A4, common.EqM4A1, common.EqScout, common.EqSG556,
		common.EqAUG, common.EqAWP, common.EqScar20, common.EqG3SG1, common.EqZeus,
		common.EqKevlar, common.EqHelmet, common.EqBomb, common.EqKnife, common.EqDefuseKit,
		common.EqWorld, common.EqDecoy, common.EqMolotov, common.EqIncendiary,
		common.EqFlash, common.EqSmoke, common.EqHE,
	}
}

func getWeaponClasses() map[common.EquipmentType]string {
	return map[common.EquipmentType]string{
		// Pistols
		common.EqDeagle:       "Pistol",
		common.EqDualBerettas: "Pistol",
		common.EqFiveSeven:    "Pistol",
		common.EqGlock:        "Pistol",
		common.EqP250:         "Pistol",
		common.EqP2000:        "Pistol",
		common.EqTec9:         "Pistol",
		common.EqUSP:          "Pistol",
		common.EqCZ:           "Pistol",
		common.EqRevolver:     "Pistol",

		// SMGs
		common.EqMP7:  "SMG",
		common.EqMP9:  "SMG",
		common.EqMP5:  "SMG",
		common.EqUMP:  "SMG",
		common.EqP90:  "SMG",
		common.EqBizon:"SMG",
		common.EqMac10:"SMG",

		// Rifles
		common.EqAK47:  "Rifle",
		common.EqAUG:   "Rifle",
		common.EqFamas: "Rifle",
		common.EqGalil: "Rifle",
		common.EqM4A4:  "Rifle",
		common.EqM4A1:  "Rifle",
		common.EqSG556: "Rifle",

		// Sniper Rifles
		common.EqAWP:    "SniperRifle",
		common.EqG3SG1:  "SniperRifle",
		common.EqScar20: "SniperRifle",
		common.EqScout:  "SniperRifle",

		// Heavy
		common.EqM249:    "Heavy",
		common.EqNegev:   "Heavy",
		common.EqMag7:    "Heavy",
		common.EqNova:    "Heavy",
		common.EqSawedOff: "Heavy",
		common.EqXM1014:  "Heavy",

		// Grenades
		common.EqFlash:     "Grenade",
		common.EqHE:        "Grenade",
		common.EqSmoke:     "Grenade",
		common.EqMolotov:   "Grenade",
		common.EqIncendiary:"Grenade",
		common.EqDecoy:     "Grenade",

		// C4
		common.EqBomb: "C4",

		// Knife
		common.EqKnife: "Knife",

		// Equipment
		common.EqKevlar:   "Equipment",
		common.EqHelmet:   "Equipment",
		common.EqDefuseKit:"Equipment",
		common.EqZeus:     "Equipment",
	}
}
