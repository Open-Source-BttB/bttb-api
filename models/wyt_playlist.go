package models

import (
	"bttb/db"
)

type WytPlaylist struct {
	ID          string  `json:"id"`
	YtID        *string `json:"ytid,omitempty"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
}

// UpsertWytPlaylist handles playlists that may have NULL ytid (for individual videos)
func UpsertWytPlaylist(ytid *string, title, description string) (*WytPlaylist, error) {
	var query string
	var args []interface{}

	if ytid != nil && *ytid != "" {
		// For playlists with ytid, use conflict resolution
		query = `
            INSERT INTO wyt_playlists (ytid, title, description)
            VALUES ($1, $2, $3)
            ON CONFLICT (ytid) WHERE ytid IS NOT NULL DO UPDATE SET
                title = EXCLUDED.title,
                description = EXCLUDED.description,
                updated_at = NOW()
            RETURNING id, ytid, title, description
        `
		args = []interface{}{*ytid, title, description}
	} else {
		// For individual videos (NULL ytid), just insert
		query = `
            INSERT INTO wyt_playlists (ytid, title, description)
            VALUES (NULL, $1, $2)
            RETURNING id, ytid, title, description
        `
		args = []interface{}{title, description}
	}

	row := db.DB.QueryRow(query, args...)
	var p WytPlaylist
	var ytidNull interface{}
	if err := row.Scan(&p.ID, &ytidNull, &p.Title, &p.Description); err != nil {
		return nil, err
	}

	// Handle nullable ytid
	if ytidNull != nil {
		ytidStr := ytidNull.(string)
		p.YtID = &ytidStr
	}

	return &p, nil
}

func GetWytPlaylistByID(id string) (*WytPlaylist, error) {
	row := db.DB.QueryRow(`
        SELECT id, ytid, title, description FROM wyt_playlists WHERE id = $1
    `, id)
	var p WytPlaylist
	var ytidNull interface{}
	if err := row.Scan(&p.ID, &ytidNull, &p.Title, &p.Description); err != nil {
		return nil, err
	}

	// Handle nullable ytid
	if ytidNull != nil {
		ytidStr := ytidNull.(string)
		p.YtID = &ytidStr
	}

	return &p, nil
}

func GetWytPlaylistByYtID(ytid string) (*WytPlaylist, error) {
	row := db.DB.QueryRow(`
        SELECT id, ytid, title, description FROM wyt_playlists WHERE ytid = $1
    `, ytid)
	var p WytPlaylist
	var ytidNull interface{}
	if err := row.Scan(&p.ID, &ytidNull, &p.Title, &p.Description); err != nil {
		return nil, err
	}

	// Handle nullable ytid
	if ytidNull != nil {
		ytidStr := ytidNull.(string)
		p.YtID = &ytidStr
	}

	return &p, nil
}
