package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"
)

type UserEmailMetric struct {
	BaseMetric
}

func NewUserEmailMetric() UserEmailMetric {
	return UserEmailMetric{BaseMetric: NewMetric("user_email", "User Email")}
}

func (m UserEmailMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	_ = period
	if user, ok := reporting.UserContextFrom(ctx); ok && user.Email != "" {
		return user.Email, nil
	}

	userID, err := requireUserID(ctx)
	if err != nil {
		return "", err
	}

	var email string
	if err := db.QueryRowContext(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&email); err != nil {
		return "", err
	}

	return email, nil
}
