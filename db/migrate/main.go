package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"

	bdb "bttb/db"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	up := flag.Bool("up", false, "Apply all pending migrations")
	down := flag.Bool("down", false, "Rollback the last migration")
	forceVer := flag.Int("force", -1, "Force set schema version (clears dirty state). Use after a failed migration, e.g. -force=16")
	path := flag.String("path", "file://db/migrations", "Migrations path (e.g., file://db/migrations)")
	flag.Parse()

	if !*up && !*down && *forceVer < 0 {
		log.Fatalf("Please provide one flag: -up, -down, or -force=N")
	}

	dbURL := bdb.GetDbURL()

	// Open DB for driver-based migration (more robust than DSN-only)
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Could not connect to database: %v", err)
	}
	defer db.Close()

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		log.Fatalf("Could not create migration driver: %v", err)
	}

	m, err := migrate.NewWithDatabaseInstance(*path, "postgres", driver)
	if err != nil {
		log.Fatalf("Could not create migrate instance: %v", err)
	}

	if *up {
		if err := m.Up(); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("Migration up failed: %v", err)
		}
		fmt.Println("Migrations applied successfully.")
		return
	}
	if *down {
		if err := m.Steps(-1); err != nil && err != migrate.ErrNoChange {
			log.Fatalf("Migration down failed: %v", err)
		}
		fmt.Println("Rolled back last migration.")
		return
	}
	if *forceVer >= 0 {
		if err := m.Force(*forceVer); err != nil {
			log.Fatalf("Force version failed: %v", err)
		}
		fmt.Printf("Forced schema version to %d (dirty cleared).\n", *forceVer)
		return
	}
}
