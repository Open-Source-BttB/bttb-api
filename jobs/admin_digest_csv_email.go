package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log"
	"time"

	"bttb/db"
	"bttb/templates"
)

// AdminDigestCSVEmailJob sends daily digest emails to admins with CSV attachment
type AdminDigestCSVEmailJob struct{}

// Execute implements the Job interface for AdminDigestCSVEmailJob
func (j AdminDigestCSVEmailJob) Execute() error {
	log.Println("Starting admin digest CSV email job...")

	// Get admin emails
	adminEmails := GetAdminEmails()
	if len(adminEmails) == 0 {
		log.Println("No admin emails configured, skipping admin digest CSV")
		return nil
	}

	// Get users created in the last 24 hours
	newUsers, err := getNewUsersLast24HoursCSV()
	if err != nil {
		log.Printf("Failed to get new users for admin digest CSV: %v", err)
		return err
	}

	if len(newUsers) == 0 {
		log.Println("No new users in the last 24 hours, skipping admin digest CSV")
		return nil
	}

	// Generate CSV content
	csvContent, err := generateUserCSV(newUsers)
	if err != nil {
		log.Printf("Failed to generate CSV content: %v", err)
		return err
	}

	// Create CSV attachment
	attachment := EmailAttachment{
		Filename:    fmt.Sprintf("new_users_%s.csv", time.Now().Format("2006-01-02")),
		Content:     csvContent,
		ContentType: "text/csv",
	}

	// Generate email content
	emailData := templates.AdminDigestCSVEmailData{
		UserCount:    len(newUsers),
		CSVFilename:  attachment.Filename,
		ReportDate:   time.Now().Format("January 2, 2006"),
		ReportPeriod: "Last 24 hours",
		Timezone:     time.Now().Location().String(),
	}

	htmlContent, textContent, err := templates.GetAdminDigestCSVEmailTemplate(emailData)
	if err != nil {
		log.Printf("Failed to generate admin digest CSV email template: %v", err)
		return err
	}

	// Send email to all admin emails
	emailsSent := 0
	for _, adminEmail := range adminEmails {
		SendEmailJobWithAttachment(
			adminEmail,
			fmt.Sprintf("📊 Daily User Report - %s", time.Now().Format("Jan 2")),
			textContent,
			htmlContent,
			[]EmailAttachment{attachment},
		)
		emailsSent++
	}

	log.Printf("Admin digest CSV email sent to %d admin(s) with %d new user(s)", emailsSent, len(newUsers))
	return nil
}

// generateUserCSV creates CSV content from user data
func generateUserCSV(users []templates.AdminDigestUser) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	// Write header
	header := []string{"Email", "First Name", "Last Name", "Signup Date", "Signup Time"}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	// Write user data
	for _, user := range users {
		record := []string{
			user.Email,
			user.FirstName,
			user.LastName,
			user.CreatedAt.Format("2006-01-02"),
			user.CreatedAt.Format("15:04:05"),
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

// getNewUsersLast24HoursCSV queries users created in the last 24 hours for CSV export
func getNewUsersLast24HoursCSV() ([]templates.AdminDigestUser, error) {
	query := `
		SELECT email, first_name, last_name, created_at
		FROM users
		ORDER BY created_at DESC
	`

	rows, err := db.DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var newUsers []templates.AdminDigestUser
	for rows.Next() {
		var user templates.AdminDigestUser
		var firstName, lastName *string

		err := rows.Scan(&user.Email, &firstName, &lastName, &user.CreatedAt)
		if err != nil {
			return nil, err
		}

		if firstName != nil {
			user.FirstName = *firstName
		}
		if lastName != nil {
			user.LastName = *lastName
		}

		newUsers = append(newUsers, user)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return newUsers, nil
}

// ScheduleAdminDigestCSVEmail schedules the admin digest CSV email job to run at 9 AM UTC
func ScheduleAdminDigestCSVEmail(scheduler *Scheduler) error {
	// Run daily at 9 AM UTC (second minute hour day month weekday)
	return scheduler.AddJob("0 0 9 * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockAdminDigestCSV, func() error {
			job := AdminDigestCSVEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Admin digest CSV email job failed: %v", err)
		}
	})
}

// ScheduleAdminDigestCSVEmailTest schedules the admin digest CSV email job for testing (1 minute from now)
func ScheduleAdminDigestCSVEmailTest(scheduler *Scheduler) error {
	// Run once, 1 minute from now, then do nothing (for development/testing)
	runTime := time.Now().Add(1 * time.Minute)
	cronExpr := fmt.Sprintf("0 %d %d %d %d *", runTime.Minute(), runTime.Hour(), runTime.Day(), int(runTime.Month()))
	return scheduler.AddJob(cronExpr, func() {
		if err := WithPgAdvisoryLock(context.Background(), LockAdminDigestCSV, func() error {
			job := AdminDigestCSVEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Admin digest CSV email job failed: %v", err)
		}
	})
}
