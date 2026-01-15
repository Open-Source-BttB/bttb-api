package metrics

import (
	"context"
	"fmt"
	"time"

	"bttb/reporting"
)

func requireUserID(ctx context.Context) (string, error) {
	userID, ok := reporting.UserIDFromContext(ctx)
	if !ok {
		return "", fmt.Errorf("reporting: user context is required for this metric")
	}
	return userID, nil
}

func periodBoundsUTC(period reporting.Period) (time.Time, time.Time, *time.Location, error) {
	startUTC, endUTC, loc, err := period.BoundsUTC()
	if err != nil {
		return time.Time{}, time.Time{}, nil, err
	}
	return startUTC, endUTC, loc, nil
}

func initUserValueMap(userIDs []string, defaultValue reporting.MetricValue) map[string]reporting.MetricValue {
	values := make(map[string]reporting.MetricValue, len(userIDs))
	for _, id := range userIDs {
		values[id] = defaultValue
	}
	return values
}
