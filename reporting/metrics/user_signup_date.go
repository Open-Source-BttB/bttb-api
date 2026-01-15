package metrics

import (
	"context"
	"database/sql"
	"time"

	"bttb/reporting"
)

type UserSignupDateMetric struct {
	BaseMetric
}

func NewUserSignupDateMetric() UserSignupDateMetric {
	return UserSignupDateMetric{BaseMetric: NewMetric("user_signup_date", "User Signup Date")}
}

func (m UserSignupDateMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	_, _, loc, err := periodBoundsUTC(period)
	if err != nil {
		return "", err
	}

	if user, ok := reporting.UserContextFrom(ctx); ok && !user.SignupAt.IsZero() {
		return user.SignupAt.In(loc).Format(time.RFC3339), nil
	}

	userID, err := requireUserID(ctx)
	if err != nil {
		return "", err
	}

	var createdAt time.Time
	if err := db.QueryRowContext(ctx, `SELECT created_at FROM users WHERE id = $1`, userID).Scan(&createdAt); err != nil {
		return "", err
	}
	return createdAt.In(loc).Format(time.RFC3339), nil
}
