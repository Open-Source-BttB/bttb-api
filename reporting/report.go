package reporting

import (
	"context"
	"fmt"
)

func RunReport(ctx context.Context, report ReportDefinition, users []UserID) ([]Row, []Column, error) {
	results := []MetricResult{}
	columns := []Column{}

	for _, key := range report.Metrics {
		metric, ok := GetMetric(key)
		if !ok {
			return nil, nil, fmt.Errorf("reporting: metric %q not registered", key)
		}

		columns = append(columns, metric.Columns()...)

		res, err := metric.Compute(ctx, users)
		if err != nil {
			return nil, nil, fmt.Errorf("reporting: metric %q failed: %w", key, err)
		}
		results = append(results, res)
	}

	columns = filterColumns(columns, report.Columns)
	rows := mergeResults(users, results, report.Columns)
	return rows, columns, nil
}

func mergeResults(users []UserID, results []MetricResult, allowedColumns []string) []Row {
	rows := make([]Row, 0, len(users))
	allowed := toSet(allowedColumns)

	for _, user := range users {
		row := Row{"user_id": user}

		for _, res := range results {
			if data, ok := res[user]; ok {
				for key, value := range data {
					if len(allowed) > 0 {
						if _, ok := allowed[key]; !ok {
							continue
						}
					}
					row[key] = value
				}
			}
		}

		rows = append(rows, row)
	}

	return rows
}

func filterColumns(columns []Column, allowedColumns []string) []Column {
	if len(allowedColumns) == 0 {
		return columns
	}

	allowed := toSet(allowedColumns)
	filtered := make([]Column, 0, len(columns))
	for _, col := range columns {
		if _, ok := allowed[col.Key]; ok {
			filtered = append(filtered, col)
		}
	}
	return filtered
}

func toSet(items []string) map[string]struct{} {
	if len(items) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}
	return set
}
