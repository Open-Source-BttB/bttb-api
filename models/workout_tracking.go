package models

import (
	"bttb/db"
)

type WorkoutTracking struct {
	ID        int64  `json:"id"`
	UserID    string `json:"user_id"`
	WorkoutID string `json:"workout_id"`
	YtVideoID string `json:"yt_video_id"`
	Start     int    `json:"start"`
	Q25       int    `json:"q_25"`
	Q50       int    `json:"q_50"`
	Q75       int    `json:"q_75"`
	Complete  int    `json:"complete"`
}

func UpsertWorkoutTrackingProgress(t WorkoutTracking) error {
	_, err := db.DB.Exec(`
        INSERT INTO workout_tracking (user_id, workout_id, yt_video_id, start, q_25, q_50, q_75, complete)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
        ON CONFLICT (user_id, workout_id, yt_video_id) DO UPDATE SET
            start = workout_tracking.start + EXCLUDED.start,
            q_25 = workout_tracking.q_25 + EXCLUDED.q_25,
            q_50 = workout_tracking.q_50 + EXCLUDED.q_50,
            q_75 = workout_tracking.q_75 + EXCLUDED.q_75,
            complete = workout_tracking.complete + EXCLUDED.complete,
            updated_at = NOW()
    `, t.UserID, t.WorkoutID, t.YtVideoID, t.Start, t.Q25, t.Q50, t.Q75, t.Complete)
	return err
}
