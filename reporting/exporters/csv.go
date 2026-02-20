package exporters

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"time"

	"bttb/reporting"
)

type CSVExporter struct {
	location *time.Location
}

func NewCSVExporter() CSVExporter {
	return CSVExporter{location: time.Local}
}

func NewCSVExporterWithLocation(location *time.Location) CSVExporter {
	if location == nil {
		location = time.Local
	}
	return CSVExporter{location: location}
}

func (e CSVExporter) Export(rows []reporting.Row, columns []reporting.Column) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	header := make([]string, 0, len(columns))
	for _, col := range columns {
		header = append(header, col.Label)
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	for _, row := range rows {
		record := make([]string, 0, len(columns))
		for _, col := range columns {
			record = append(record, formatValue(row[col.Key], col, e.location))
		}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func formatValue(value any, col reporting.Column, location *time.Location) string {
	switch v := value.(type) {
	case nil:
		return ""
	case time.Time:
		return formatTimeByColumn(v, col, location)
	case *time.Time:
		if v == nil {
			return ""
		}
		return formatTimeByColumn(*v, col, location)
	case string:
		return v
	case []byte:
		return string(v)
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}

func formatTimeByColumn(value time.Time, col reporting.Column, location *time.Location) string {
	if location != nil {
		value = value.In(location)
	}
	switch col.Key {
	case "report_date":
		return value.Format("01/02/2006")
	case "user_signup_date", "user_confirmed_at":
		return value.Format("01/02/2006 15:04:05")
	default:
		return value.Format(time.RFC3339)
	}
}
