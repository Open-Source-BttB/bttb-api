# Reporting Module

This module follows the metric-first, column-driven design from the spec.

## Core types

- `reporting.Column` defines dynamic columns (`Key`, `Label`, `Type`).
- `reporting.Row` is a dynamic row (`map[string]any`).
- `reporting.Metric` provides `Key`, `Columns`, and `Compute`.
- `reporting.ReportDefinition` declares which metric keys (and optional column filter).
- `reporting.Exporter` exports rows + columns (CSV included).
- `reporting.Period` and `reporting.WithPeriod()` provide time window context.

## Creating a metric

1. Add a new file in `reporting/metrics/`.
2. Implement `Metric` and self-register in `init()`:

```
type MyMetric struct{}

func (m *MyMetric) Key() string { return "my_metric" }

func (m *MyMetric) Columns() []reporting.Column {
	return []reporting.Column{
		{Key: "my_column", Label: "My Column", Type: reporting.ColumnTypeNumber},
	}
}

func (m *MyMetric) Compute(ctx context.Context, users []reporting.UserID) (reporting.MetricResult, error) {
	// TODO: query DB once and return per-user values.
	return reporting.MetricResult{}, nil
}

func init() {
	_ = reporting.RegisterMetric(&MyMetric{})
}
```

## Running a report

```
period := reporting.Period{
	Start:    time.Now().Add(-24 * time.Hour),
	End:      time.Now(),
	Timezone: "America/Chicago",
}

ctx := reporting.WithPeriod(context.Background(), period)
users, _ := reporting.ListUserRegistrations(ctx, period)

report := reporting.ReportDefinition{
	Metrics: []string{"user_profile", "video_progress"},
	Columns: []string{"user_email", "video_start", "video_100"}, // optional filter
}

rows, columns, err := reporting.RunReport(ctx, report, users)
```

## Exporting

```
exporter := exporters.NewCSVExporter()
csvBytes, err := exporter.Export(rows, columns)
```

## CLI usage

Run a report from the command line:

```
go run ./cmd/reporting \
  --timezone America/Chicago \
  --metrics user_profile,video_progress,user_ai_messages \
  --columns user_email,video_start,video_100 \
  --start 2026-01-13 \
  --end 2026-01-14 \
  --output /tmp/daily_user_report.csv
```

- If `--start`/`--end` are omitted, it defaults to the last 24 hours.
- Use `--metrics all` to run every registered metric.

Send the report by email instead of writing a file:

```
go run ./cmd/reporting \
  --timezone America/Chicago \
  --metrics user_profile,video_progress,user_ai_messages \
  --emails admin@example.com,ops@example.com \
  --subject "Daily User Report"
```
