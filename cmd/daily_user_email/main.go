package main

import (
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

	job := jobs.DailyUserEmailJob{}
	if err := job.Execute(); err != nil {
		log.Fatalf("daily user email job failed: %v", err)
	}

	log.Println("daily user email job completed")
}
