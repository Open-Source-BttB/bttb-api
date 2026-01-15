package metrics

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"bttb/db"
	"bttb/reporting"
)

func getDB() (*sql.DB, error) {
	if db.DB == nil {
		return nil, fmt.Errorf("reporting: database connection is nil")
	}
	return db.DB, nil
}

func periodBoundsUTC(ctx context.Context) (time.Time, time.Time, error) {
	period, ok := reporting.PeriodFrom(ctx)
	if !ok {
		return time.Time{}, time.Time{}, fmt.Errorf("reporting: period is required in context")
	}
	startUTC, endUTC, _, err := period.BoundsUTC()
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return startUTC, endUTC, nil
}

func toUserIDs(users []reporting.UserID) []string {
	ids := make([]string, 0, len(users))
	for _, user := range users {
		ids = append(ids, string(user))
	}
	return ids
}
