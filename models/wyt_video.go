package models

import (
	"bttb/db"

	"github.com/lib/pq"
)

type WytVideo struct {
	ID           string  `json:"id"`
	YtID         string  `json:"ytid"`
	PlaylistID   *string `json:"playlist_id,omitempty"`
	Title        string  `json:"title"`
	Description  string  `json:"description"`
	ThumbnailURL string  `json:"thumbnail_url"`
	Duration     int     `json:"duration"`
	PLevel       int     `json:"plevel"`
	OrderIndex   float64 `json:"order_index"`
}

func UpsertWytVideo(v WytVideo) (*WytVideo, error) {
	row := db.DB.QueryRow(`
        INSERT INTO wyt_videos (ytid, playlist_id, title, description, thumbnail_url, duration, plevel, order_index)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
        ON CONFLICT (ytid) DO UPDATE SET
            playlist_id = EXCLUDED.playlist_id,
            title = EXCLUDED.title,
            description = EXCLUDED.description,
            thumbnail_url = EXCLUDED.thumbnail_url,
            duration = EXCLUDED.duration,
            plevel = EXCLUDED.plevel,
            order_index = EXCLUDED.order_index,
            updated_at = NOW()
        RETURNING id, ytid, playlist_id, title, description, COALESCE(thumbnail_url, ''), COALESCE(duration, 0), plevel, order_index
    `, v.YtID, v.PlaylistID, v.Title, v.Description, v.ThumbnailURL, v.Duration, v.PLevel, v.OrderIndex)
	var r WytVideo
	if err := row.Scan(&r.ID, &r.YtID, &r.PlaylistID, &r.Title, &r.Description, &r.ThumbnailURL, &r.Duration, &r.PLevel, &r.OrderIndex); err != nil {
		return nil, err
	}
	return &r, nil
}

func ListWytVideosByPlaylist(playlistID string) ([]WytVideo, error) {
	rows, err := db.DB.Query(`
        SELECT id, ytid, playlist_id, title, description, COALESCE(thumbnail_url, ''), COALESCE(duration, 0), plevel, order_index
        FROM wyt_videos
        WHERE playlist_id = $1
        ORDER BY order_index ASC
    `, playlistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WytVideo{}
	for rows.Next() {
		var v WytVideo
		if err := rows.Scan(&v.ID, &v.YtID, &v.PlaylistID, &v.Title, &v.Description, &v.ThumbnailURL, &v.Duration, &v.PLevel, &v.OrderIndex); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func ListWytVideosByYouTubeIDs(ids []string) ([]WytVideo, error) {
	if len(ids) == 0 {
		return []WytVideo{}, nil
	}
	// Build ANY($1) array param
	query := `
        SELECT id, ytid, playlist_id, title, description, COALESCE(thumbnail_url, ''), COALESCE(duration, 0), plevel, order_index
        FROM wyt_videos
        WHERE ytid = ANY($1)
        ORDER BY order_index ASC
    `
	rows, err := db.DB.Query(query, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WytVideo{}
	for rows.Next() {
		var v WytVideo
		if err := rows.Scan(&v.ID, &v.YtID, &v.PlaylistID, &v.Title, &v.Description, &v.ThumbnailURL, &v.Duration, &v.PLevel, &v.OrderIndex); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
