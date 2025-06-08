package main

import (
	"context"
	"cs2demoparser/internal/database"
	"cs2demoparser/internal/services/parser"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables from OS")
	}
	deleteFlag := flag.Bool("delete", false, "Delete a match by demo file path")
	flag.Parse()

	if len(flag.Args()) != 1 {
		fmt.Println("Usage: go run cmd/parser/main.go [-delete] <path_to_demo_file>")
		os.Exit(1)
	}
	rawDemoPath := flag.Arg(0)
	demoPath, err := filepath.Abs(rawDemoPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting absolute path for demo file: %v\n", err)
		os.Exit(1)
	}

	db, err := database.NewConnection()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Unable to connect to database: %v\n", err)
		os.Exit(1)
	}
	defer db.Close(context.Background())

	if err := database.RegisterCustomTypes(db); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to register custom types: %v\n", err)
		os.Exit(1)
	}

	if *deleteFlag {
		fmt.Printf("Deleting match data for demo file: %s\n", demoPath)
		if err := database.DeleteMatchByDemoPath(context.Background(), db, demoPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error deleting match: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Successfully deleted match data.")
	} else {
		fmt.Printf("Parsing demo file: %s\n", demoPath)
		p := parser.NewParser(db)
		if err := p.Parse(demoPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing demo: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Successfully parsed demo and inserted data into the database.")
	}
}
