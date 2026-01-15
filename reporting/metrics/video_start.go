package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"

	"github.com/lib/pq"
)

type VideoStartMetric struct {
	BaseMetric
}

func NewVideoStartMetric() VideoStartMetric {
	return VideoStartMetric{BaseMetric: NewMetric("video_start", "Video Start")}
}

func (m VideoStartMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return 0, err
	}

	startUTC, endUTC, _, err := periodBoundsUTC(period)
	if err != nil {
		return 0, err
	}

	var count int64
	if err := db.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(start), 0) FROM workout_tracking WHERE user_id = $1 AND updated_at >= $2 AND updated_at <= $3`,
		userID,
		startUTC,
		endUTC,
	).Scan(&count); err != nil {
		return 0, err
	}

	return count, nil
}

func (m VideoStartMetric) GetMetrics(ctx context.Context, db *sql.DB, userIDs []string, period reporting.Period) (map[string]reporting.MetricValue, error) {
	values := initUserValueMap(userIDs, int64(0))
	if len(userIDs) == 0 {
		return values, nil
	}

	startUTC, endUTC, _, err := periodBoundsUTC(period)
	if err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(
		ctx,
		`SELECT user_id, COALESCE(SUM(start), 0)
		FROM workout_tracking
		WHERE user_id = ANY($1)
			AND updated_at >= $2
			AND updated_at <= $3
		GROUP BY user_id`,
		pq.Array(userIDs),
		startUTC,
		endUTC,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var userID string
		var count int64
		if err := rows.Scan(&userID, &count); err != nil {
			return nil, err
		}
		values[userID] = count
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return values, nil
}
