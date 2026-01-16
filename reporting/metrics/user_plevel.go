package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"

	"github.com/lib/pq"
)

const UserPLevelMetricKey = "user_plevel"

type UserPLevelMetric struct{}

func NewUserPLevelMetric() *UserPLevelMetric {
	return &UserPLevelMetric{}
}

func (m *UserPLevelMetric) Key() string {
	return UserPLevelMetricKey
}

func (m *UserPLevelMetric) Columns() []reporting.Column {
	return []reporting.Column{
		{Key: "user_plevel", Label: "User P. Level", Type: reporting.ColumnTypeString},
	}
}

func (m *UserPLevelMetric) Compute(ctx context.Context, users []reporting.UserID) (reporting.MetricResult, error) {
	result := reporting.MetricResult{}
	if len(users) == 0 {
		return result, nil
	}

	conn, err := getDB()
	if err != nil {
		return nil, err
	}

	_, endUTC, err := periodBoundsUTC(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := conn.QueryContext(
		ctx,
		`SELECT DISTINCT ON (user_id) user_id, plevel, computed_at
		FROM user_plevels
		WHERE user_id = ANY($1) AND computed_at <= $2
		ORDER BY user_id, computed_at DESC`,
		pq.Array(toUserIDs(users)),
		endUTC,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			userID     string
			plevel     sql.NullString
			computedAt sql.NullTime
		)
		if err := rows.Scan(&userID, &plevel, &computedAt); err != nil {
			return nil, err
		}
		_ = computedAt
		data := map[string]any{}
		if plevel.Valid {
			data["user_plevel"] = plevel.String
		}
		result[reporting.UserID(userID)] = data
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func init() {
	_ = reporting.RegisterMetric(NewUserPLevelMetric())
}
