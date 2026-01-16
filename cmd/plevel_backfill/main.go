package main

import (
	"context"
	"log"

	"bttb/db"
	"bttb/jobs"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	db.InitDB()
	defer db.DB.Close()

	if err := jobs.RunUserPLevelBackfill(context.Background()); err != nil {
		log.Fatalf("plevel backfill failed: %v", err)
	}
	log.Println("plevel backfill complete")
}
