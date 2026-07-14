package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type Workout struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	UName         string    `json:"uname"`
	Day           time.Time `json:"day"` // date-only
	Description   string    `json:"description"`
	PlaylistID    string    `json:"playlist_id"`
	PlaylistTitle string    `json:"playlist_title"`
}

func UpsertWorkoutByDay(day time.Time, name, uname, description, playlistID string) (*Workout, error) {
	// If playlistID is blank, use NULL; otherwise use the value
	var playlistIDPtr interface{}
	if playlistID == "" {
		playlistIDPtr = nil
	} else {
		playlistIDPtr = playlistID
	}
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
    `, day, name, uname, description, playlistIDPtr)
	var w Workout
	var playlistIDNull sql.NullString
	if err := row.Scan(&w.ID, &w.Name, &w.UName, &w.Day, &w.Description, &playlistIDNull); err != nil {
		return nil, err
	}
	if playlistIDNull.Valid {
		w.PlaylistID = playlistIDNull.String
	} else {
		w.PlaylistID = ""
	}
	return &w, nil
}

func GetWorkoutByDay(day time.Time, strict bool) (*Workout, error) {
	var w Workout
	var playlistIDNull sql.NullString
	var query string
	if strict {
		query = `
			SELECT id, name, uname, day, description, playlist_id 
			FROM workouts 
			WHERE day = $1
		`
	} else {
		query = `
			SELECT id, name, uname, day, description, playlist_id 
			FROM workouts 
			WHERE day <= $1 AND playlist_id IS NOT NULL
			ORDER BY day DESC
			LIMIT 1
		`
	}
	row := db.DB.QueryRow(query, day)
	err := row.Scan(&w.ID, &w.Name, &w.UName, &w.Day, &w.Description, &playlistIDNull)
	if err != nil {
		if err == sql.ErrNoRows {
			// No workout found
			return nil, nil
		}
		return nil, err
	}
	if playlistIDNull.Valid {
		w.PlaylistID = playlistIDNull.String
	} else {
		w.PlaylistID = ""
	}
	return &w, nil
}

// ListWorkouts returns workouts ordered by day desc with pagination
func ListWorkouts(limit, offset int) ([]Workout, error) {
	rows, err := db.DB.Query(`
        SELECT 
            w.id, w.name, w.uname, w.day, w.description, w.playlist_id,
            p.title AS playlist_title
        FROM workouts w
        LEFT JOIN wyt_playlists p ON w.playlist_id = p.id
        ORDER BY w.day DESC
        LIMIT $1 OFFSET $2
    `, limit, offset)

	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workout
	for rows.Next() {
		var w Workout
		var playlistIDNull sql.NullString
		var playlistTitle sql.NullString
		if err := rows.Scan(&w.ID, &w.Name, &w.UName, &w.Day, &w.Description, &playlistIDNull, &playlistTitle); err != nil {
			return nil, err
		}
		if playlistIDNull.Valid {
			w.PlaylistID = playlistIDNull.String
		} else {
			w.PlaylistID = ""
		}
		if playlistTitle.Valid {
			w.PlaylistTitle = playlistTitle.String
		} else {
			w.PlaylistTitle = ""
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetWorkoutYouTubePlaylistIDForDay returns the YouTube playlist ID (ytid) for the
// workout on the given day. Only matches workouts whose playlist has a non-NULL
// ytid (real YouTube playlists, not single-video entries). Returns sql.ErrNoRows
// when there is no such workout for the day.
func GetWorkoutYouTubePlaylistIDForDay(day time.Time) (string, error) {
	var ytPlaylistID string
	err := db.DB.QueryRow(`
		SELECT p.ytid
		FROM workouts w
		JOIN wyt_playlists p ON w.playlist_id = p.id
		WHERE w.day = $1 AND p.ytid IS NOT NULL
	`, day).Scan(&ytPlaylistID)
	if err != nil {
		return "", err
	}
	return ytPlaylistID, nil
}

// CountWorkouts returns the total number of workout rows (for pagination).
func CountWorkouts() (int, error) {
	var total int
	if err := db.DB.QueryRow(`SELECT COUNT(*) FROM workouts`).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}
