package services

import (
	"context"
	"database/sql"

	"bttb/reporting"
)

type ReportingService struct {
	reporter *reporting.ReportService
}

func NewReportingService(conn *sql.DB) *ReportingService {
	return &ReportingService{reporter: reporting.NewReportService(conn)}
}

func (s *ReportingService) Generate(ctx context.Context, defs []reporting.MetricDefinition, period reporting.Period) ([]reporting.Metric, error) {
	return s.reporter.Generate(ctx, defs, period)
}
