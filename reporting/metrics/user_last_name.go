package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"
)

type UserLastNameMetric struct {
	BaseMetric
}

func NewUserLastNameMetric() UserLastNameMetric {
	return UserLastNameMetric{BaseMetric: NewMetric("user_last_name", "User L. Name")}
}

func (m UserLastNameMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	_ = period
	if user, ok := reporting.UserContextFrom(ctx); ok && user.LastName != "" {
		return user.LastName, nil
	}

	userID, err := requireUserID(ctx)
	if err != nil {
		return "", err
	}

	var lastName sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT last_name FROM users WHERE id = $1`, userID).Scan(&lastName); err != nil {
		return "", err
	}
	if lastName.Valid {
		return lastName.String, nil
	}
	return "", nil
}
