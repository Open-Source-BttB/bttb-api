package reporting

import (
	"context"
	"database/sql"
	"fmt"
)

type MetricValue interface{}

type Metric struct {
	ID    string
	Label string
	Value MetricValue
}

type MetricDefinition interface {
	ID() string
	Label() string
	GetMetric(ctx context.Context, db *sql.DB, period Period) (MetricValue, error)
}

type BulkMetricDefinition interface {
	MetricDefinition
	GetMetrics(ctx context.Context, db *sql.DB, userIDs []string, period Period) (map[string]MetricValue, error)
}

type FormulaMetric interface {
	MetricDefinition
	Dependencies() []string
	Compute(ctx context.Context, deps map[string]MetricValue, period Period) (MetricValue, error)
}

func NewMetric(id, label string, value MetricValue) (Metric, error) {
	if err := ValidateMetricValue(value); err != nil {
		return Metric{}, err
	}
	return Metric{ID: id, Label: label, Value: value}, nil
}

func ValidateMetricValue(value MetricValue) error {
	switch value.(type) {
	case string,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		float32, float64:
		return nil
	default:
		return fmt.Errorf("reporting: invalid metric value type %T", value)
	}
}
