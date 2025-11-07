package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"

	bdb "bttb/db"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	only := flag.String("only", "", "Run only the named seed (e.g., surveys)")
	flag.Parse()

	db, err := sql.Open("postgres", bdb.GetDbURL())
	if err != nil {
		log.Fatalf("Could not connect to database: %v", err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		log.Fatalf("Could not begin transaction: %v", err)
	}

	runSeed := func(name string, fn func(*sql.Tx) error) {
		if *only != "" && *only != name {
			return
		}
		if err := fn(tx); err != nil {
			tx.Rollback()
			log.Fatalf("Seed '%s' failed: %v", name, err)
		}
		fmt.Printf("Seed '%s' applied.\n", name)
	}

	// Register seeds here
	runSeed("ais", seedAIs)
	runSeed("surveys", seedSurveys)
	runSeed("librarian_agent", seedLibrarianAgent)

	if err := tx.Commit(); err != nil {
		log.Fatalf("Could not commit transaction: %v", err)
	}

	fmt.Println("Database seeded successfully.")
}
