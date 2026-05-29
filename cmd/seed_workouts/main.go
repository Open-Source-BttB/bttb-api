// Dev-only script: backfills missing workouts for UI load testing.
// Never run in production — the program panics when APP_ENV=production.
//
// Usage:
//
//	go run ./cmd/seed_workouts
//	go run ./cmd/seed_workouts -dry-run
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"bttb/db"

	"github.com/joho/godotenv"
)

const (
	periodStart = "2025-09-01"
	periodEnd   = "2026-06-02"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "print planned inserts without writing to the database")
	flag.Parse()

	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	if os.Getenv("APP_ENV") == "production" {
		panic("refusing to seed workouts: APP_ENV=production")
	}

	db.InitDB()
	defer db.DB.Close()

	start, err := time.Parse("2006-01-02", periodStart)
	if err != nil {
		log.Fatalf("invalid period start: %v", err)
	}
	end, err := time.Parse("2006-01-02", periodEnd)
	if err != nil {
		log.Fatalf("invalid period end: %v", err)
	}

	existing, err := loadExistingDays(start, end)
	if err != nil {
		log.Fatalf("load existing workouts: %v", err)
	}

	playlists, err := loadPlaylistPool()
	if err != nil {
		log.Fatalf("load playlists: %v", err)
	}
	if len(playlists) == 0 {
		log.Fatal("no playlists with videos found — import playlists first (POST /wytprocess)")
	}

	var inserted, skipped int
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		if existing[key] {
			skipped++
			continue
		}

		name := fmt.Sprintf("Workout %s", key)
		uname := fmt.Sprintf("workout%s", day.Format("20060102"))
		playlistID := pickPlaylistID(day, playlists)

		if *dryRun {
			pl := "NULL"
			if playlistID != "" {
				pl = playlistID
			}
			log.Printf("[dry-run] would insert day=%s name=%q playlist_id=%s", key, name, pl)
			inserted++
			continue
		}

		ts := time.Date(day.Year(), day.Month(), day.Day(), 8, 0, 0, 0, time.UTC)
		_, err := db.DB.Exec(`
			INSERT INTO workouts (day, name, uname, description, playlist_id, created_at, updated_at)
			VALUES ($1, $2, $3, '', $4, $5, $5)
		`, day, name, uname, nullUUID(playlistID), ts)
		if err != nil {
			log.Fatalf("insert day %s: %v", key, err)
		}
		inserted++
	}

	log.Printf("done: inserted=%d skipped_existing=%d period=%s..%s dry_run=%v",
		inserted, skipped, periodStart, periodEnd, *dryRun)
}

func loadExistingDays(start, end time.Time) (map[string]bool, error) {
	rows, err := db.DB.Query(`
		SELECT day FROM workouts WHERE day >= $1 AND day <= $2
	`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]bool)
	for rows.Next() {
		var day time.Time
		if err := rows.Scan(&day); err != nil {
			return nil, err
		}
		out[day.Format("2006-01-02")] = true
	}
	return out, rows.Err()
}

type playlistRow struct {
	ID    string
	Title string
}

// loadPlaylistPool prefers playlists already linked to workouts, then any playlist with videos.
func loadPlaylistPool() ([]playlistRow, error) {
	rows, err := db.DB.Query(`
		SELECT DISTINCT p.id, p.title
		FROM wyt_playlists p
		WHERE p.id IN (
			SELECT DISTINCT playlist_id FROM workouts WHERE playlist_id IS NOT NULL
		)
		   OR p.id IN (
			SELECT DISTINCT playlist_id FROM wyt_videos WHERE playlist_id IS NOT NULL
		)
		ORDER BY p.title
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []playlistRow
	for rows.Next() {
		var r playlistRow
		if err := rows.Scan(&r.ID, &r.Title); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// pickPlaylistID mirrors existing dev data: most days have a playlist, some do not.
// Rotation is deterministic per day so re-runs stay consistent for missing days only.
func pickPlaylistID(day time.Time, playlists []playlistRow) string {
	ordinal := int(day.Unix() / 86400)
	// ~36% of seeded days have no playlist (matches current local sample: 4/11).
	if ordinal%11 < 4 {
		return ""
	}
	return playlists[ordinal%len(playlists)].ID
}

func nullUUID(id string) interface{} {
	if id == "" {
		return nil
	}
	return id
}
