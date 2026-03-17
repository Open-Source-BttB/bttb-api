package models

import (
	"bttb/db"
	"errors"
	"strings"

	"github.com/lib/pq"
)

type YoutubeRVTracking struct {
	ID             int64  `json:"id"`
	UserID         string `json:"user_id"`
	YtVideoID      string `json:"yt_video_id"`
	Query          string `json:"query"`
	ConversationID string `json:"conversation_id"`
	Ready          int    `json:"ready"`
	Start          int    `json:"start"`
	Q25            int    `json:"q_25"`
	Q50            int    `json:"q_50"`
	Q75            int    `json:"q_75"`
	Complete       int    `json:"complete"`
}

func BulkInsertYoutubeRVTracking(userID, conversationID, query string, videoIDs []string) error {
	userID = strings.TrimSpace(userID)
	conversationID = strings.TrimSpace(conversationID)
	if userID == "" || conversationID == "" {
		return errors.New("user_id and conversation_id are required")
	}
	if len(videoIDs) == 0 {
		return nil
	}

	unique := make([]string, 0, len(videoIDs))
	seen := make(map[string]struct{}, len(videoIDs))
	for _, id := range videoIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil
	}

	_, err := db.DB.Exec(`
		INSERT INTO youtube_rv_tracking (user_id, yt_video_id, query, conversation_id)
		SELECT $1, x.yt_video_id, $2, $3
		FROM UNNEST($4::text[]) AS x(yt_video_id)
		ON CONFLICT (user_id, yt_video_id, conversation_id) DO NOTHING
	`, userID, strings.TrimSpace(query), conversationID, pq.Array(unique))
	return err
}

func UpsertYoutubeRVProgress(t YoutubeRVTracking) error {
	t.UserID = strings.TrimSpace(t.UserID)
	t.YtVideoID = strings.TrimSpace(t.YtVideoID)
	t.ConversationID = strings.TrimSpace(t.ConversationID)
	if t.UserID == "" || t.YtVideoID == "" || t.ConversationID == "" {
		return errors.New("user_id, yt_video_id and conversation_id are required")
	}

	_, err := db.DB.Exec(`
		INSERT INTO youtube_rv_tracking (
			user_id, yt_video_id, query, conversation_id, ready, start, q_25, q_50, q_75, complete
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (user_id, yt_video_id, conversation_id) DO UPDATE SET
			ready = youtube_rv_tracking.ready + EXCLUDED.ready,
			start = youtube_rv_tracking.start + EXCLUDED.start,
			q_25 = youtube_rv_tracking.q_25 + EXCLUDED.q_25,
			q_50 = youtube_rv_tracking.q_50 + EXCLUDED.q_50,
			q_75 = youtube_rv_tracking.q_75 + EXCLUDED.q_75,
			complete = youtube_rv_tracking.complete + EXCLUDED.complete,
			updated_at = NOW()
	`, t.UserID, t.YtVideoID, strings.TrimSpace(t.Query), t.ConversationID, t.Ready, t.Start, t.Q25, t.Q50, t.Q75, t.Complete)
	return err
}

func ListYoutubeRVTrackingYouTubeIDsByConversationID(conversationID string) ([]string, error) {
	conversationID = strings.TrimSpace(conversationID)
	if conversationID == "" {
		return nil, errors.New("conversation_id is required")
	}

	rows, err := db.DB.Query(`
		SELECT DISTINCT yt_video_id
		FROM youtube_rv_tracking
		WHERE conversation_id = $1
	`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		id = strings.TrimSpace(id)
		if id != "" {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}
