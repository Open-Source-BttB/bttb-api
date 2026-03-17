package metrics

import (
	"context"

	"bttb/reporting"

	"github.com/lib/pq"
)

const VideoDetailMetricKey = "video_detail"

type VideoDetailMetric struct{}

func NewVideoDetailMetric() *VideoDetailMetric {
	return &VideoDetailMetric{}
}

func (m *VideoDetailMetric) Key() string {
	return VideoDetailMetricKey
}

// No aggregate columns — all data is in detail rows.
func (m *VideoDetailMetric) Columns() []reporting.Column {
	return nil
}

func (m *VideoDetailMetric) Compute(_ context.Context, _ []reporting.UserID) (reporting.MetricResult, error) {
	return reporting.MetricResult{}, nil
}

func (m *VideoDetailMetric) DetailColumns() []reporting.Column {
	return []reporting.Column{
		{Key: "video_type", Label: "Video Type", Type: reporting.ColumnTypeString},
		{Key: "workout_id", Label: "Workout ID", Type: reporting.ColumnTypeString},
		{Key: "yt_video_id", Label: "YT Video ID", Type: reporting.ColumnTypeString},
		{Key: "yt_video_url", Label: "YT Video URL", Type: reporting.ColumnTypeString},
		{Key: "video_query", Label: "Video Query", Type: reporting.ColumnTypeString},
		{Key: "video_ready", Label: "Video Ready", Type: reporting.ColumnTypeNumber},
		{Key: "video_start", Label: "Video Start", Type: reporting.ColumnTypeNumber},
		{Key: "video_25", Label: "Video 25", Type: reporting.ColumnTypeNumber},
		{Key: "video_50", Label: "Video 50", Type: reporting.ColumnTypeNumber},
		{Key: "video_75", Label: "Video 75", Type: reporting.ColumnTypeNumber},
		{Key: "video_100", Label: "Video 100", Type: reporting.ColumnTypeNumber},
	}
}

func (m *VideoDetailMetric) ComputeDetail(ctx context.Context, users []reporting.UserID) (reporting.DetailMetricResult, error) {
	result := reporting.DetailMetricResult{}
	if len(users) == 0 {
		return result, nil
	}

	conn, err := getDB()
	if err != nil {
		return nil, err
	}

	startUTC, endUTC, err := periodBoundsUTC(ctx)
	if err != nil {
		return nil, err
	}

	userIDs := pq.Array(toUserIDs(users))

	// Workout videos: one row per (user, workout, video)
	wRows, err := conn.QueryContext(ctx,
		`SELECT user_id, workout_id, yt_video_id, start, q_25, q_50, q_75, complete
		FROM workout_tracking
		WHERE user_id = ANY($1)
			AND updated_at >= $2
			AND updated_at <= $3
		ORDER BY user_id, workout_id, yt_video_id`,
		userIDs, startUTC, endUTC,
	)
	if err != nil {
		return nil, err
	}
	defer wRows.Close()

	for wRows.Next() {
		var (
			userID    string
			workoutID string
			videoID   string
			start     int64
			q25       int64
			q50       int64
			q75       int64
			complete  int64
		)
		if err := wRows.Scan(&userID, &workoutID, &videoID, &start, &q25, &q50, &q75, &complete); err != nil {
			return nil, err
		}
		uid := reporting.UserID(userID)
		result[uid] = append(result[uid], reporting.Row{
			"video_type":   "workout",
			"workout_id":   workoutID,
			"yt_video_id":  videoID,
			"yt_video_url": "https://www.youtube.com/watch?v=" + videoID,
			"video_query":  "",
			"video_ready":  int64(0),
			"video_start":  start,
			"video_25":     q25,
			"video_50":     q50,
			"video_75":     q75,
			"video_100":    complete,
		})
	}
	if err := wRows.Err(); err != nil {
		return nil, err
	}

	// Recommended videos: one row per (user, video, conversation)
	rvRows, err := conn.QueryContext(ctx,
		`SELECT user_id, yt_video_id, query, ready, start, q_25, q_50, q_75, complete
		FROM youtube_rv_tracking
		WHERE user_id = ANY($1)
			AND updated_at >= $2
			AND updated_at <= $3
		ORDER BY user_id, updated_at`,
		userIDs, startUTC, endUTC,
	)
	if err != nil {
		return nil, err
	}
	defer rvRows.Close()

	for rvRows.Next() {
		var (
			userID   string
			videoID  string
			query    string
			ready    int64
			start    int64
			q25      int64
			q50      int64
			q75      int64
			complete int64
		)
		if err := rvRows.Scan(&userID, &videoID, &query, &ready, &start, &q25, &q50, &q75, &complete); err != nil {
			return nil, err
		}
		uid := reporting.UserID(userID)
		result[uid] = append(result[uid], reporting.Row{
			"video_type":   "recommended",
			"workout_id":   "",
			"yt_video_id":  videoID,
			"yt_video_url": "https://www.youtube.com/watch?v=" + videoID,
			"video_query":  query,
			"video_ready":  ready,
			"video_start":  start,
			"video_25":     q25,
			"video_50":     q50,
			"video_75":     q75,
			"video_100":    complete,
		})
	}
	if err := rvRows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func init() {
	_ = reporting.RegisterMetric(NewVideoDetailMetric())
}
