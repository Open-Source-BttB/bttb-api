package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"bttb/db"
	"bttb/jobs"
	"bttb/reporting"
	"bttb/reporting/exporters"
	_ "bttb/reporting/metrics"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	db.InitDB()
	defer db.DB.Close()

	var (
		startArg string
		endArg   string
		timezone string
		metrics  string
		columns  string
		output   string
		emails   string
		subject  string
		showInfo bool
	)

	flag.StringVar(&startArg, "start", "", "Start time (RFC3339 or YYYY-MM-DD)")
	flag.StringVar(&endArg, "end", "", "End time (RFC3339 or YYYY-MM-DD)")
	flag.StringVar(&timezone, "timezone", "America/Chicago", "Timezone name (IANA)")
	flag.StringVar(&metrics, "metrics", "report_date,user_profile,video_progress,user_ai_messages,user_plevel", "Comma-separated metric keys or 'all'")
	flag.StringVar(&columns, "columns", "", "Comma-separated column keys (optional)")
	flag.StringVar(&output, "output", "", "Output file path (optional, defaults to stdout)")
	flag.StringVar(&emails, "emails", "", "Comma-separated emails to send report (optional)")
	flag.StringVar(&subject, "subject", "Reporting Export", "Email subject when using --emails")
	flag.BoolVar(&showInfo, "report_info", false, "Print report period and columns")
	flag.Parse()

	period, err := buildPeriod(startArg, endArg, timezone)
	if err != nil {
		exitWithError(err)
	}

	ctx := reporting.WithPeriod(context.Background(), period)
	// users, err := reporting.ListUserRegistrations(ctx, period)
	users, err := reporting.ListAllUsers(ctx)
	if err != nil {
		exitWithError(err)
	}

	report := reporting.ReportDefinition{
		Metrics: resolveMetricKeys(metrics),
		Columns: parseList(columns),
	}

	rows, cols, err := reporting.RunReport(ctx, report, users)
	if err != nil {
		exitWithError(err)
	}

	if showInfo {
		fmt.Printf("Report period: %s to %s (%s)\n",
			period.Start.Format(time.RFC3339),
			period.End.Format(time.RFC3339),
			period.Timezone,
		)
		fmt.Printf("Report users: %d\n", len(users))
		fmt.Println("Report columns:")
		for _, col := range cols {
			fmt.Printf("- %s (%s)\n", col.Label, col.Key)
		}
	}

	loc, locErr := time.LoadLocation(period.Timezone)
	if locErr != nil {
		exitWithError(locErr)
	}
	exporter := exporters.NewCSVExporterWithLocation(loc)
	data, err := exporter.Export(rows, cols)
	if err != nil {
		exitWithError(err)
	}

	recipientList := parseList(emails)
	if len(recipientList) > 0 {
		filename := fmt.Sprintf("report_%s.csv", time.Now().Format("2006-01-02"))
		attachment := jobs.EmailAttachment{
			Filename:    filename,
			Content:     data,
			ContentType: "text/csv",
		}
		body := fmt.Sprintf("Report generated for %s to %s (%s).",
			period.Start.Format(time.RFC3339),
			period.End.Format(time.RFC3339),
			period.Timezone,
		)

		for _, email := range recipientList {
			jobs.SendEmail(jobs.EmailJob{
				To:          email,
				Subject:     subject,
				TextContent: body,
				HTMLContent: "",
				Attachments: []jobs.EmailAttachment{attachment},
			})
		}
		return
	}

	if output == "" {
		_, _ = os.Stdout.Write(data)
		return
	}

	if err := os.WriteFile(output, data, 0o644); err != nil {
		exitWithError(err)
	}
}

func buildPeriod(startArg, endArg, timezone string) (reporting.Period, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return reporting.Period{}, err
	}

	now := time.Now().In(loc)
	start := now.Add(-24 * time.Hour)
	end := now

	if startArg != "" {
		start, err = parseTimeInLocation(startArg, loc, false)
		if err != nil {
			return reporting.Period{}, err
		}
	}
	if endArg != "" {
		end, err = parseTimeInLocation(endArg, loc, true)
		if err != nil {
			return reporting.Period{}, err
		}
	}

	return reporting.Period{
		Start:    start,
		End:      end,
		Timezone: timezone,
	}, nil
}

func parseTimeInLocation(value string, loc *time.Location, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.In(loc), nil
	}

	if t, err := time.ParseInLocation("2006-01-02", value, loc); err == nil {
		if endOfDay {
			return t.Add(23*time.Hour + 59*time.Minute + 59*time.Second), nil
		}
		return t, nil
	}

	return time.Time{}, fmt.Errorf("invalid time %q (expected RFC3339 or YYYY-MM-DD)", value)
}

func resolveMetricKeys(input string) []string {
	if strings.EqualFold(strings.TrimSpace(input), "all") {
		metrics := reporting.ListMetrics()
		keys := make([]string, 0, len(metrics))
		for _, metric := range metrics {
			keys = append(keys, metric.Key())
		}
		return keys
	}
	return parseList(input)
}

func parseList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func exitWithError(err error) {
	fmt.Fprintln(os.Stderr, err.Error())
	os.Exit(1)
}
