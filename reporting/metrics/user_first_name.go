package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"
)

type UserFirstNameMetric struct {
	BaseMetric
}

func NewUserFirstNameMetric() UserFirstNameMetric {
	return UserFirstNameMetric{BaseMetric: NewMetric("user_first_name", "User F. Name")}
}

func (m UserFirstNameMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	_ = period
	if user, ok := reporting.UserContextFrom(ctx); ok && user.FirstName != "" {
		return user.FirstName, nil
	}

	userID, err := requireUserID(ctx)
	if err != nil {
		return "", err
	}

	var firstName sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT first_name FROM users WHERE id = $1`, userID).Scan(&firstName); err != nil {
		return "", err
	}
	if firstName.Valid {
		return firstName.String, nil
	}
	return "", nil
}
