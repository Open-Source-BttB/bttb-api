package jobs

import (
	"context"
	"fmt"
	"log"
	"time"

	"bttb/db"
	"bttb/templates"
	"bttb/utils"
)

// AdminDigestEmailJob sends daily digest emails to admins about new users
type AdminDigestEmailJob struct{}

// Execute implements the Job interface for AdminDigestEmailJob
func (j AdminDigestEmailJob) Execute() error {
	log.Println("Starting admin digest email job...")

	// Get admin emails
	adminEmails := GetAdminEmails()
	if len(adminEmails) == 0 {
		log.Println("No admin emails configured, skipping admin digest")
		return nil
	}

	// Get users created in the last 24 hours
	newUsers, err := getNewUsersLast24Hours()
	if err != nil {
		log.Printf("Failed to get new users for admin digest: %v", err)
		return err
	}

	if len(newUsers) == 0 {
		log.Println("No new users in the last 24 hours, skipping admin digest")
		return nil
	}

	// Generate email content
	emailData := templates.AdminDigestEmailData{
		NewUsers: newUsers,
	}

	htmlContent, textContent, err := templates.GetAdminDigestEmailTemplate(emailData)
	if err != nil {
		log.Printf("Failed to generate admin digest email template: %v", err)
		return err
	}

	// Send email to all admin emails
	appName := utils.GetEnv("APP_NAME", "App")
	subject := fmt.Sprintf("📊 Daily User Digest - %s", appName)
	emailsSent := 0
	for _, adminEmail := range adminEmails {
		SendEmailJobWithTemplate(
			adminEmail,
			subject,
			textContent,
			htmlContent,
		)
		emailsSent++
	}

	log.Printf("Admin digest email sent to %d admin(s) about %d new user(s)", emailsSent, len(newUsers))
	return nil
}

// getNewUsersLast24Hours queries users created in the last 24 hours
func getNewUsersLast24Hours() ([]templates.AdminDigestUser, error) {
	query := `
		SELECT email, first_name, last_name, created_at
		FROM users
		WHERE created_at >= NOW() - INTERVAL '24 hours'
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

// ScheduleAdminDigestEmail schedules the admin digest email job to run at 9 AM UTC
func ScheduleAdminDigestEmail(scheduler *Scheduler) error {
	// Run daily at 9 AM UTC (second minute hour day month weekday)
	return scheduler.AddJob("0 0 9 * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockAdminDigestEmail, func() error {
			job := AdminDigestEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Admin digest email job failed: %v", err)
		}
	})
}

func ScheduleAdminDigestEmailTest(scheduler *Scheduler) error {
	// Run once, 1 minute from now, then do nothing (for development/testing)
	runTime := time.Now().Add(1 * time.Minute)
	cronExpr := fmt.Sprintf("0 %d %d %d %d *", runTime.Minute(), runTime.Hour(), runTime.Day(), int(runTime.Month()))
	return scheduler.AddJob(cronExpr, func() {
		if err := WithPgAdvisoryLock(context.Background(), LockAdminDigestEmail, func() error {
			job := AdminDigestEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Admin digest email job failed: %v", err)
		}
	})
}
