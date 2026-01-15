package reporting

import (
	"context"
	"database/sql"

	"github.com/lib/pq"
)

type videoProgressRow struct {
	Start    int64
	Q25      int64
	Q50      int64
	Q75      int64
	Complete int64
}

func loadVideoProgressBulk(ctx context.Context, db *sql.DB, userIDs []string, period Period) (map[string]videoProgressRow, error) {
	results := make(map[string]videoProgressRow, len(userIDs))
	if len(userIDs) == 0 {
		return results, nil
	}

	startUTC, endUTC, _, err := period.BoundsUTC()
	if err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(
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
		var row videoProgressRow
		if err := rows.Scan(&userID, &row.Start, &row.Q25, &row.Q50, &row.Q75, &row.Complete); err != nil {
			return nil, err
		}
		results[userID] = row
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return results, nil
}
