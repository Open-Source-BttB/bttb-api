# Reporting Module

This module provides a small framework to define report metrics and resolve them for a time period.

## Core types

- `reporting.Metric`: `{ID, Label, Value}` with `Value` restricted to string or number.
- `reporting.Period`: `Start`, `End`, and `Timezone` (IANA tz string).
- `reporting.MetricDefinition`: implement `GetMetric(ctx, db, period)`.

## Creating a metric

1. Add a new file in `reporting/metrics/`.
2. Implement `MetricDefinition`:

```
type MyMetric struct {
	BaseMetric
}

func NewMyMetric() MyMetric {
	return MyMetric{BaseMetric: NewMetric("my_metric", "My Metric")}
}

func (m MyMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	// TODO: query DB or compute.
	return 0, nil
}
```

## Bulk metrics (optimized)

For metrics that can be computed for many users in one query, implement `BulkMetricDefinition`:

```
func (m MyMetric) GetMetrics(ctx context.Context, db *sql.DB, userIDs []string, period reporting.Period) (map[string]reporting.MetricValue, error) {
	// TODO: query DB with user_id = ANY($1) and return a value per user ID.
	return map[string]reporting.MetricValue{}, nil
}
```

## Generating a report

Use the reporting service directly or through `services.ReportingService`:

```
period := reporting.Period{
	Start:    time.Now().Add(-24 * time.Hour),
	End:      time.Now(),
	Timezone: "UTC",
}

defs := []reporting.MetricDefinition{
	metrics.NewUserEmailMetric(),
	metrics.NewVideo100Metric(),
}

reporter := reporting.NewReportService(nil) // nil uses db.DB
metrics, err := reporter.Generate(ctx, defs, period)
```

## Generating a per-user report

For user-scoped metrics, pass a `UserContext` per user and generate rows:

```
users, _ := reporting.ListUserRegistrations(ctx, nil, period)
userReporter := reporting.NewUserReportService(nil)
rows, err := userReporter.Generate(ctx, users, defs, period)
```
