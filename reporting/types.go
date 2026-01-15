package reporting

import "context"

type UserID string

type ColumnType string

const (
	ColumnTypeString ColumnType = "string"
	ColumnTypeNumber ColumnType = "number"
	ColumnTypeDate   ColumnType = "date"
)

type Column struct {
	Key   string
	Label string
	Type  ColumnType
}

type Row map[string]any

type MetricResult map[UserID]map[string]any

type Metric interface {
	Key() string
	Columns() []Column
	Compute(ctx context.Context, users []UserID) (MetricResult, error)
}

type ReportDefinition struct {
	Metrics []string
	Columns []string
}
