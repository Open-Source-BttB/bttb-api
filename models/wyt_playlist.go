package models

import (
	"bttb/db"
)

type WytPlaylist struct {
	ID          string `json:"id"`
	YtID        string `json:"ytid"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

func UpsertWytPlaylistByYtID(ytid, title, description string) (*WytPlaylist, error) {
	row := db.DB.QueryRow(`
        INSERT INTO wyt_playlists (ytid, title, description)
        VALUES ($1, $2, $3)
        ON CONFLICT (ytid) DO UPDATE SET
            title = EXCLUDED.title,
            description = EXCLUDED.description,
            updated_at = NOW()
        RETURNING id, ytid, title, description
    `, ytid, title, description)
	var p WytPlaylist
	if err := row.Scan(&p.ID, &p.YtID, &p.Title, &p.Description); err != nil {
		return nil, err
	}
	return &p, nil
}

func GetWytPlaylistByID(id string) (*WytPlaylist, error) {
	row := db.DB.QueryRow(`
        SELECT id, ytid, title, description FROM wyt_playlists WHERE id = $1
    `, id)
	var p WytPlaylist
	if err := row.Scan(&p.ID, &p.YtID, &p.Title, &p.Description); err != nil {
		return nil, err
	}
	return &p, nil
}

func GetWytPlaylistByYtID(ytid string) (*WytPlaylist, error) {
	row := db.DB.QueryRow(`
        SELECT id, ytid, title, description FROM wyt_playlists WHERE ytid = $1
    `, ytid)
	var p WytPlaylist
	if err := row.Scan(&p.ID, &p.YtID, &p.Title, &p.Description); err != nil {
		return nil, err
	}
	return &p, nil
}
