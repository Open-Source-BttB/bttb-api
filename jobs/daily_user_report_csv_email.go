package jobs

import (
	"context"
	"fmt"
	"log"
	"time"

	"bttb/reporting"
	"bttb/reporting/exporters"
	"bttb/reporting/metrics"
	"bttb/templates"
	"bttb/utils"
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

	ctx := reporting.WithPeriod(context.Background(), period)
	users, err := reporting.ListAllUsersIncludingUnconfirmed(ctx)
	if err != nil {
		log.Printf("Failed to load user registrations: %v", err)
		return err
	}

	if len(users) == 0 {
		log.Println("No users found, skipping daily user report CSV")
		return nil
	}

	report := reporting.ReportDefinition{
		Metrics: []string{
			metrics.ReportDateMetricKey,
			metrics.UserProfileMetricKey,
			metrics.VideoDetailMetricKey,
			metrics.UserAIMessagesMetricKey,
			metrics.UserPLevelMetricKey,
		},
	}

	rows, columns, err := reporting.RunReport(ctx, report, users)
	if err != nil {
		log.Printf("Failed to generate report metrics: %v", err)
		return err
	}

	loc, locErr := time.LoadLocation(period.Timezone)
	if locErr != nil {
		log.Printf("Failed to load report timezone: %v", locErr)
		return locErr
	}
	exporter := exporters.NewCSVExporterWithLocation(loc)
	csvContent, err := exporter.Export(rows, columns)
	if err != nil {
		log.Printf("Failed to generate CSV content: %v", err)
		return err
	}

	reportDate := time.Now().In(mustLoadLocation("America/Chicago")).Format("January 2, 2006")
	attachment := EmailAttachment{
		Filename:    fmt.Sprintf("daily_user_report_%s.csv", time.Now().Format("01_02_2006")),
		Content:     csvContent,
		ContentType: "text/csv",
	}

	emailData := templates.AdminDigestCSVEmailData{
		UserCount:    len(users),
		CSVFilename:  attachment.Filename,
		ReportDate:   reportDate,
		ReportPeriod: "Last 24 hours",
		Timezone:     "America/Chicago",
	}

	htmlContent, textContent, err := templates.GetAdminDigestCSVEmailTemplate(emailData)
	if err != nil {
		log.Printf("Failed to generate admin digest CSV email template: %v", err)
		return err
	}

	appName := utils.GetEnv("APP_NAME", "")
	emailsSent := 0
	for _, adminEmail := range adminEmails {
		SendEmailJobWithAttachment(
			adminEmail,
			fmt.Sprintf("Daily User Report %s - %s", appName, reportDate),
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

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// ScheduleDailyUserReportCSVEmail schedules the daily user report CSV email job.
func ScheduleDailyUserReportCSVEmail(scheduler *Scheduler) error {
	// Schedule at 12:10 AM America/Chicago time (10 minutes after midnight)
	return scheduler.AddJob("CRON_TZ=America/Chicago 0 10 0 * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockDailyUserReport, func() error {
			job := DailyUserReportCSVEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Daily user report CSV email job failed: %v", err)
		}
	})
}

func ScheduleDailyUserReportCSVEmailTest(scheduler *Scheduler) error {
	// Run once, 1 minute from now, then do nothing (for development/testing)
	runTime := time.Now().Add(1 * time.Minute)
	cronExpr := fmt.Sprintf("0 %d %d %d %d *", runTime.Minute(), runTime.Hour(), runTime.Day(), int(runTime.Month()))
	return scheduler.AddJob(cronExpr, func() {
		if err := WithPgAdvisoryLock(context.Background(), LockDailyUserReport, func() error {
			job := DailyUserReportCSVEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Daily user report CSV email job failed: %v", err)
		}
	})
}
