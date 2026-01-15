package reporting

import (
	"context"
	"database/sql"
	"fmt"
)

type UserReportRow struct {
	User    UserContext
	Metrics []Metric
}

type UserReportService struct {
	reporter *ReportService
	db       *sql.DB
}

func NewUserReportService(conn *sql.DB) *UserReportService {
	return &UserReportService{
		reporter: NewReportService(conn),
		db:       conn,
	}
}

func (s *UserReportService) Generate(ctx context.Context, users []UserContext, defs []MetricDefinition, period Period) ([]UserReportRow, error) {
	if _, err := period.Validate(); err != nil {
		return nil, err
	}

	if s.reporter == nil || s.reporter.db == nil {
		return nil, ErrDatabaseNil
	}

	rows := make([]UserReportRow, 0, len(users))
	userIDs := make([]string, 0, len(users))
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
		rows = append(rows, UserReportRow{User: user, Metrics: make([]Metric, 0, len(defs))})
	}

	videoMetricIDs := map[string]struct{}{
		"video_start": {},
		"video_25":    {},
		"video_50":    {},
		"video_75":    {},
		"video_100":   {},
	}
	requestedVideoMetrics := map[string]struct{}{}
	for _, def := range defs {
		if def == nil {
			return nil, fmt.Errorf("reporting: metric definition is nil")
		}
		if _, ok := videoMetricIDs[def.ID()]; ok {
			requestedVideoMetrics[def.ID()] = struct{}{}
		}
	}

	videoBulk := map[string]videoProgressRow{}
	if len(requestedVideoMetrics) > 0 {
		var err error
		videoBulk, err = loadVideoProgressBulk(ctx, s.reporter.db, userIDs, period)
		if err != nil {
			return nil, fmt.Errorf("reporting: video progress bulk failed: %w", err)
		}
	}

	for _, def := range defs {
		if def == nil {
			return nil, fmt.Errorf("reporting: metric definition is nil")
		}

		if _, ok := requestedVideoMetrics[def.ID()]; ok {
			for idx, user := range users {
				row := videoBulk[user.ID]
				var value MetricValue
				switch def.ID() {
				case "video_start":
					value = row.Start
				case "video_25":
					value = row.Q25
				case "video_50":
					value = row.Q50
				case "video_75":
					value = row.Q75
				case "video_100":
					value = row.Complete
				default:
					value = int64(0)
				}
				metric, err := NewMetric(def.ID(), def.Label(), value)
				if err != nil {
					return nil, err
				}
				rows[idx].Metrics = append(rows[idx].Metrics, metric)
			}
			continue
		}

		if bulk, ok := def.(BulkMetricDefinition); ok {
			values, err := bulk.GetMetrics(ctx, s.reporter.db, userIDs, period)
			if err != nil {
				return nil, fmt.Errorf("reporting: metric %q failed: %w", def.ID(), err)
			}

			for idx, user := range users {
				value, exists := values[user.ID]
				if !exists {
					return nil, fmt.Errorf("reporting: metric %q missing value for user %q", def.ID(), user.ID)
				}
				metric, err := NewMetric(def.ID(), def.Label(), value)
				if err != nil {
					return nil, err
				}
				rows[idx].Metrics = append(rows[idx].Metrics, metric)
			}
			continue
		}

		for idx, user := range users {
			userCtx := WithUserContext(ctx, user)
			value, err := def.GetMetric(userCtx, s.reporter.db, period)
			if err != nil {
				return nil, fmt.Errorf("reporting: metric %q failed: %w", def.ID(), err)
			}
			metric, err := NewMetric(def.ID(), def.Label(), value)
			if err != nil {
				return nil, err
			}
			rows[idx].Metrics = append(rows[idx].Metrics, metric)
		}
	}

	return rows, nil
}
