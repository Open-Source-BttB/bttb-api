package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"
)

type UserPLevelMetric struct {
	BaseMetric
}

func NewUserPLevelMetric() UserPLevelMetric {
	return UserPLevelMetric{BaseMetric: NewMetric("user_p_level", "User P. Level")}
}

func (m UserPLevelMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	_ = ctx
	_ = db
	_ = period
	// TODO: calculate the user's P Level within the period.
	return 0, nil
}
