package metrics

import (
	"context"
	"time"

	"bttb/reporting"
)

const ReportDateMetricKey = "report_date"

type ReportDateMetric struct{}

func NewReportDateMetric() *ReportDateMetric {
	return &ReportDateMetric{}
}

func (m *ReportDateMetric) Key() string {
	return ReportDateMetricKey
}

func (m *ReportDateMetric) Columns() []reporting.Column {
	return []reporting.Column{
		{Key: "report_date", Label: "ReportDate (Last 24Hours)", Type: reporting.ColumnTypeDate},
	}
}

func (m *ReportDateMetric) Compute(ctx context.Context, users []reporting.UserID) (reporting.MetricResult, error) {
	result := reporting.MetricResult{}
	if len(users) == 0 {
		return result, nil
	}

	reportTime := time.Now()
	for _, user := range users {
		result[user] = map[string]any{"report_date": reportTime}
	}
	return result, nil
}

func init() {
	_ = reporting.RegisterMetric(NewReportDateMetric())
}
