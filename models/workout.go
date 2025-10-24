package models

import (
	"bttb/db"
	"time"
)

type Workout struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	UName       string    `json:"uname"`
	Day         time.Time `json:"day"` // date-only
	Description string    `json:"description"`
	PlaylistID  string    `json:"playlist_id"`
}

func UpsertWorkoutByDay(day time.Time, name, uname, description, playlistID string) (*Workout, error) {
	row := db.DB.QueryRow(`
        INSERT INTO workouts (day, name, uname, description, playlist_id)
        VALUES ($1, $2, $3, $4, $5)
        ON CONFLICT (day) DO UPDATE SET
            name = EXCLUDED.name,
            uname = EXCLUDED.uname,
            description = EXCLUDED.description,
            playlist_id = EXCLUDED.playlist_id,
            updated_at = NOW()
        RETURNING id, name, uname, day, description, playlist_id
    `, day, name, uname, description, playlistID)
	var w Workout
	if err := row.Scan(&w.ID, &w.Name, &w.UName, &w.Day, &w.Description, &w.PlaylistID); err != nil {
		return nil, err
	}
	return &w, nil
}

func GetWorkoutByDay(day time.Time) (*Workout, error) {
	var w Workout
	row := db.DB.QueryRow(`
        SELECT id, name, uname, day, description, playlist_id 
        FROM workouts 
        WHERE day <= $1
        ORDER BY day DESC
        LIMIT 1
    `, day)
	if err := row.Scan(&w.ID, &w.Name, &w.UName, &w.Day, &w.Description, &w.PlaylistID); err != nil {
		return nil, err
	}
	return &w, nil
}
