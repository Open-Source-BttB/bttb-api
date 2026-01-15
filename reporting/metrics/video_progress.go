package metrics

import (
	"context"

	"bttb/reporting"

	"github.com/lib/pq"
)

const VideoProgressMetricKey = "video_progress"

type VideoProgressMetric struct{}

func NewVideoProgressMetric() *VideoProgressMetric {
	return &VideoProgressMetric{}
}

func (m *VideoProgressMetric) Key() string {
	return VideoProgressMetricKey
}

func (m *VideoProgressMetric) Columns() []reporting.Column {
	return []reporting.Column{
		{Key: "video_start", Label: "Video Start", Type: reporting.ColumnTypeNumber},
		{Key: "video_25", Label: "Video 25", Type: reporting.ColumnTypeNumber},
		{Key: "video_50", Label: "Video 50", Type: reporting.ColumnTypeNumber},
		{Key: "video_75", Label: "Video 75", Type: reporting.ColumnTypeNumber},
		{Key: "video_100", Label: "Video 100", Type: reporting.ColumnTypeNumber},
	}
}

func (m *VideoProgressMetric) Compute(ctx context.Context, users []reporting.UserID) (reporting.MetricResult, error) {
	result := reporting.MetricResult{}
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

	rows, err := conn.QueryContext(
		ctx,
		`SELECT user_id,
			COALESCE(SUM(start), 0),
			COALESCE(SUM(q_25), 0),
			COALESCE(SUM(q_50), 0),
			COALESCE(SUM(q_75), 0),
			COALESCE(SUM(complete), 0)
		FROM workout_tracking
		WHERE user_id = ANY($1)
			AND updated_at >= $2
			AND updated_at <= $3
		GROUP BY user_id`,
		pq.Array(toUserIDs(users)),
		startUTC,
		endUTC,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			userID   string
			start    int64
			q25      int64
			q50      int64
			q75      int64
			complete int64
		)
		if err := rows.Scan(&userID, &start, &q25, &q50, &q75, &complete); err != nil {
			return nil, err
		}

		result[reporting.UserID(userID)] = map[string]any{
			"video_start": start,
			"video_25":    q25,
			"video_50":    q50,
			"video_75":    q75,
			"video_100":   complete,
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func init() {
	_ = reporting.RegisterMetric(NewVideoProgressMetric())
}
