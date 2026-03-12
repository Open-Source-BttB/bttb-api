package reporting

import (
	"context"
	"fmt"
)

func RunReport(ctx context.Context, report ReportDefinition, users []UserID) ([]Row, []Column, error) {
	results := []MetricResult{}
	columns := []Column{}
	detailByUser := map[UserID][]Row{}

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

		if detailMetric, ok := metric.(DetailMetric); ok {
			columns = append(columns, detailMetric.DetailColumns()...)
			detailRes, err := detailMetric.ComputeDetail(ctx, users)
			if err != nil {
				return nil, nil, fmt.Errorf("reporting: detail metric %q failed: %w", key, err)
			}
			for userID, rows := range detailRes {
				detailByUser[userID] = append(detailByUser[userID], rows...)
			}
		}
	}

	columns = filterColumns(columns, report.Columns)
	rows := mergeResults(users, results, report.Columns)
	rows = expandRowsWithDetails(users, rows, detailByUser, report.Columns)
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

func expandRowsWithDetails(users []UserID, aggregateRows []Row, detailByUser map[UserID][]Row, allowedColumns []string) []Row {
	if len(detailByUser) == 0 {
		return aggregateRows
	}

	allowed := toSet(allowedColumns)
	aggregateByUser := make(map[UserID]Row, len(aggregateRows))
	for _, row := range aggregateRows {
		if user, ok := row["user_id"]; ok {
			if s, ok := user.(UserID); ok {
				aggregateByUser[s] = row
				continue
			}
			if s, ok := user.(string); ok {
				aggregateByUser[UserID(s)] = row
			}
		}
	}

	expanded := make([]Row, 0, len(aggregateRows)+len(detailByUser))
	for _, user := range users {
		mainRow, ok := aggregateByUser[user]
		if !ok {
			mainRow = Row{"user_id": user}
		}
		expanded = append(expanded, mainRow)

		for _, detail := range detailByUser[user] {
			detailRow := Row{}
			copyIfAllowed(detailRow, "user_id", mainRow["user_id"], allowed)
			copyIfAllowed(detailRow, "report_date", mainRow["report_date"], allowed)
			copyIfAllowed(detailRow, "email", mainRow["email"], allowed)
			copyIfAllowed(detailRow, "name", mainRow["name"], allowed)

			for key, value := range detail {
				copyIfAllowed(detailRow, key, value, allowed)
			}
			expanded = append(expanded, detailRow)
		}
	}

	return expanded
}

func copyIfAllowed(row Row, key string, value any, allowed map[string]struct{}) {
	if len(allowed) > 0 {
		if _, ok := allowed[key]; !ok {
			return
		}
	}
	if value == nil {
		return
	}
	row[key] = value
}
