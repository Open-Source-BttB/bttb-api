package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"
)

type UserIDMetric struct {
	BaseMetric
}

func NewUserIDMetric() UserIDMetric {
	return UserIDMetric{BaseMetric: NewMetric("user_id", "User ID")}
}

func (m UserIDMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	_ = db
	_ = period
	return requireUserID(ctx)
}
