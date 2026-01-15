package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log"
	"time"

	"bttb/db"
	"bttb/reporting"
	"bttb/reporting/metrics"
	"bttb/templates"
)

// DailyUserReportCSVEmailJob sends daily user report emails to admins with CSV attachment
type DailyUserReportCSVEmailJob struct{}

// Execute implements the Job interface for DailyUserReportCSVEmailJob
func (j DailyUserReportCSVEmailJob) Execute() error {
	log.Println("Starting daily user report CSV email job...")

	adminEmails := GetAdminEmails()
	if len(adminEmails) == 0 {
		log.Println("No admin emails configured, skipping daily user report CSV")
		return nil
	}

	period, err := buildDailyUserReportPeriod()
	if err != nil {
		log.Printf("Failed to build report period: %v", err)
		return err
	}

	ctx := context.Background()
	users, err := reporting.ListUserRegistrations(ctx, db.DB, period)
	if err != nil {
		log.Printf("Failed to load user registrations: %v", err)
		return err
	}

	if len(users) == 0 {
		log.Println("No new users in the last 24 hours, skipping daily user report CSV")
		return nil
	}

	defs := []reporting.MetricDefinition{
		metrics.NewUserIDMetric(),
		metrics.NewUserEmailMetric(),
		metrics.NewUserFirstNameMetric(),
		metrics.NewUserLastNameMetric(),
		metrics.NewUserSignupDateMetric(),
		metrics.NewVideoStartMetric(),
		metrics.NewVideo25Metric(),
		metrics.NewVideo50Metric(),
		metrics.NewVideo75Metric(),
		metrics.NewVideo100Metric(),
		metrics.NewUserAIMessagesMetric(),
	}

	reporter := reporting.NewUserReportService(db.DB)
	rows, err := reporter.Generate(ctx, users, defs, period)
	if err != nil {
		log.Printf("Failed to generate report metrics: %v", err)
		return err
	}

	csvContent, err := generateDailyUserReportCSV(rows)
	if err != nil {
		log.Printf("Failed to generate CSV content: %v", err)
		return err
	}

	reportDate := time.Now().In(mustLoadLocation("America/Chicago")).Format("January 2, 2006")
	attachment := EmailAttachment{
		Filename:    fmt.Sprintf("daily_user_report_%s.csv", time.Now().Format("2006-01-02")),
		Content:     csvContent,
		ContentType: "text/csv",
	}

	emailData := templates.AdminDigestCSVEmailData{
		UserCount:    len(users),
		CSVFilename:  attachment.Filename,
		ReportDate:   reportDate,
		ReportPeriod: "Last 24 hours (America/Chicago)",
	}

	htmlContent, textContent, err := templates.GetAdminDigestCSVEmailTemplate(emailData)
	if err != nil {
		log.Printf("Failed to generate admin digest CSV email template: %v", err)
		return err
	}

	emailsSent := 0
	for _, adminEmail := range adminEmails {
		SendEmailJobWithAttachment(
			adminEmail,
			fmt.Sprintf("Daily User Report - %s", reportDate),
			textContent,
			htmlContent,
			[]EmailAttachment{attachment},
		)
		emailsSent++
	}

	log.Printf("Daily user report CSV email sent to %d admin(s) with %d user(s)", emailsSent, len(users))
	return nil
}

func buildDailyUserReportPeriod() (reporting.Period, error) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		return reporting.Period{}, err
	}

	end := time.Now().In(loc)
	start := end.Add(-24 * time.Hour)
	return reporting.Period{
		Start:    start,
		End:      end,
		Timezone: "America/Chicago",
	}, nil
}

func generateDailyUserReportCSV(rows []reporting.UserReportRow) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	header := []string{
		"User ID",
		"User Email",
		"User F. Name",
		"User L. Name",
		"User Signup Date",
		"Video Start",
		"Video 25",
		"Video 50",
		"Video 75",
		"Video 100",
		"User MSSGS to AIs",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	for _, row := range rows {
		values := map[string]reporting.MetricValue{}
		for _, metric := range row.Metrics {
			values[metric.ID] = metric.Value
		}

		record := []string{
			formatMetricValue(values["user_id"]),
			formatMetricValue(values["user_email"]),
			formatMetricValue(values["user_first_name"]),
			formatMetricValue(values["user_last_name"]),
			formatMetricValue(values["user_signup_date"]),
			formatMetricValue(values["video_start"]),
			formatMetricValue(values["video_25"]),
			formatMetricValue(values["video_50"]),
			formatMetricValue(values["video_75"]),
			formatMetricValue(values["video_100"]),
			formatMetricValue(values["user_ai_messages"]),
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

func formatMetricValue(value reporting.MetricValue) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case int:
		return fmt.Sprintf("%d", v)
	case int8:
		return fmt.Sprintf("%d", v)
	case int16:
		return fmt.Sprintf("%d", v)
	case int32:
		return fmt.Sprintf("%d", v)
	case int64:
		return fmt.Sprintf("%d", v)
	case uint:
		return fmt.Sprintf("%d", v)
	case uint8:
		return fmt.Sprintf("%d", v)
	case uint16:
		return fmt.Sprintf("%d", v)
	case uint32:
		return fmt.Sprintf("%d", v)
	case uint64:
		return fmt.Sprintf("%d", v)
	case float32:
		return fmt.Sprintf("%g", v)
	case float64:
		return fmt.Sprintf("%g", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// ScheduleDailyUserReportCSVEmail schedules the daily user report CSV email job.
func ScheduleDailyUserReportCSVEmail(scheduler *Scheduler) error {
	return scheduler.AddJob("0 0 9 * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockDailyUserReport, func() error {
			job := DailyUserReportCSVEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Daily user report CSV email job failed: %v", err)
		}
	})
}
