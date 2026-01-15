package reporting

import (
	"context"
	"database/sql"
	"fmt"

	"bttb/db"
)

type ReportService struct {
	db *sql.DB
}

func NewReportService(conn *sql.DB) *ReportService {
	if conn == nil {
		conn = db.DB
	}
	return &ReportService{db: conn}
}

func (s *ReportService) Generate(ctx context.Context, defs []MetricDefinition, period Period) ([]Metric, error) {
	if s.db == nil {
		return nil, ErrDatabaseNil
	}
	if _, err := period.Validate(); err != nil {
		return nil, err
	}

	results := make([]Metric, 0, len(defs))
	resolved := map[string]MetricValue{}

	for _, def := range defs {
		if def == nil {
			return nil, fmt.Errorf("reporting: metric definition is nil")
		}

		var (
			value MetricValue
			err   error
		)

		if formula, ok := def.(FormulaMetric); ok {
			deps := map[string]MetricValue{}
			for _, depID := range formula.Dependencies() {
				depValue, exists := resolved[depID]
				if !exists {
					return nil, fmt.Errorf("reporting: missing dependency %q for metric %q", depID, def.ID())
				}
				deps[depID] = depValue
			}
			value, err = formula.Compute(ctx, deps, period)
		} else {
			value, err = def.GetMetric(ctx, s.db, period)
		}
		if err != nil {
			return nil, fmt.Errorf("reporting: metric %q failed: %w", def.ID(), err)
		}

		metric, err := NewMetric(def.ID(), def.Label(), value)
		if err != nil {
			return nil, err
		}
		results = append(results, metric)
		resolved[def.ID()] = value
	}

	return results, nil
}
