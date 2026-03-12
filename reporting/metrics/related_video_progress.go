package metrics

import (
	"context"

	"bttb/reporting"

	"github.com/lib/pq"
)

const RelatedVideoProgressMetricKey = "related_video_progress"

type RelatedVideoProgressMetric struct{}

func NewRelatedVideoProgressMetric() *RelatedVideoProgressMetric {
	return &RelatedVideoProgressMetric{}
}

func (m *RelatedVideoProgressMetric) Key() string {
	return RelatedVideoProgressMetricKey
}

func (m *RelatedVideoProgressMetric) Columns() []reporting.Column {
	return []reporting.Column{
		{Key: "rv_recommended", Label: "RV Recommended", Type: reporting.ColumnTypeNumber},
		{Key: "rv_ready", Label: "RV Ready", Type: reporting.ColumnTypeNumber},
		{Key: "rv_started", Label: "RV Started", Type: reporting.ColumnTypeNumber},
		{Key: "rv_completed", Label: "RV Completed", Type: reporting.ColumnTypeNumber},
	}
}

func (m *RelatedVideoProgressMetric) DetailColumns() []reporting.Column {
	return []reporting.Column{
		{Key: "rv_video_id", Label: "RV Video ID", Type: reporting.ColumnTypeString},
		{Key: "rv_query", Label: "RV Query", Type: reporting.ColumnTypeString},
		{Key: "rv_d_ready", Label: "RV D Ready", Type: reporting.ColumnTypeNumber},
		{Key: "rv_d_start", Label: "RV D Start", Type: reporting.ColumnTypeNumber},
		{Key: "rv_d_25", Label: "RV D 25", Type: reporting.ColumnTypeNumber},
		{Key: "rv_d_50", Label: "RV D 50", Type: reporting.ColumnTypeNumber},
		{Key: "rv_d_75", Label: "RV D 75", Type: reporting.ColumnTypeNumber},
		{Key: "rv_d_complete", Label: "RV D Complete", Type: reporting.ColumnTypeNumber},
	}
}

func (m *RelatedVideoProgressMetric) Compute(ctx context.Context, users []reporting.UserID) (reporting.MetricResult, error) {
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
			COUNT(*) AS recommended,
			COALESCE(SUM(ready), 0) AS ready,
			COALESCE(SUM(start), 0) AS started,
			COALESCE(SUM(complete), 0) AS completed
		FROM youtube_rv_tracking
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
			userID      string
			recommended int64
			ready       int64
			started     int64
			completed   int64
		)
		if err := rows.Scan(&userID, &recommended, &ready, &started, &completed); err != nil {
			return nil, err
		}

		result[reporting.UserID(userID)] = map[string]any{
			"rv_recommended": recommended,
			"rv_ready":       ready,
			"rv_started":     started,
			"rv_completed":   completed,
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func (m *RelatedVideoProgressMetric) ComputeDetail(ctx context.Context, users []reporting.UserID) (reporting.DetailMetricResult, error) {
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

	rows, err := conn.QueryContext(
		ctx,
		`SELECT user_id, yt_video_id, query, ready, start, q_25, q_50, q_75, complete
		FROM youtube_rv_tracking
		WHERE user_id = ANY($1)
			AND updated_at >= $2
			AND updated_at <= $3
		ORDER BY user_id, updated_at`,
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
			videoID  string
			query    string
			ready    int64
			start    int64
			q25      int64
			q50      int64
			q75      int64
			complete int64
		)
		if err := rows.Scan(&userID, &videoID, &query, &ready, &start, &q25, &q50, &q75, &complete); err != nil {
			return nil, err
		}

		result[reporting.UserID(userID)] = append(result[reporting.UserID(userID)], reporting.Row{
			"rv_video_id":   videoID,
			"rv_query":      query,
			"rv_d_ready":    ready,
			"rv_d_start":    start,
			"rv_d_25":       q25,
			"rv_d_50":       q50,
			"rv_d_75":       q75,
			"rv_d_complete": complete,
		})
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func init() {
	_ = reporting.RegisterMetric(NewRelatedVideoProgressMetric())
}
