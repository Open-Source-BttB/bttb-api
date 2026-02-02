package jobs

import (
	"context"
	"fmt"
	"log"
	"time"

	"bttb/models"
	"bttb/templates"
	"bttb/utils"
)

// DailyUserEmailJob sends daily reminder emails to all users
type DailyUserEmailJob struct{}

// Execute implements the Job interface for DailyUserEmailJob
func (j DailyUserEmailJob) Execute() error {
	log.Println("Starting daily user email job...")

	appUrlApi := utils.GetEnv("APP_URL_API", "")
	if appUrlApi == "" {
		log.Println("APP_URL_API environment variable not set, skipping daily user emails")
		return nil
	}

	emailsSent := 0
	emailsFailed := 0

	const batchSize = 500
	offset := 0
	for {
		users, err := models.ListUsersBatch(batchSize, offset)
		if err != nil {
			log.Printf("Failed to get users for daily email job: %v", err)
			return err
		}

		if len(users) == 0 {
			if offset == 0 {
				log.Println("No users found for daily email job")
			}
			break
		}

		userIDs := make([]string, 0, len(users))
		for _, user := range users {
			userIDs = append(userIDs, user.ID)
		}

		unsubscribedMap, err := models.LoadEmailUnsubscribedCategoryMapForUsers(userIDs)
		if err != nil {
			log.Printf("Failed to load unsubscribe preferences: %v", err)
			return err
		}

		for _, user := range users {
			if userCategories, ok := unsubscribedMap[user.ID]; ok {
				if _, found := userCategories[models.EmailCategoryNotification]; found {
					continue
				}
			}

			// Generate magic link for this user
			hash, err := utils.GenerateHash(32)
			if err != nil {
				log.Printf("Failed to generate hash for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}

			// Create email hash record
			emailHash := models.EmailHash{
				Email:     user.Email,
				Hash:      hash,
				ExpiresAt: time.Now().Add(time.Duration(templates.EXPIRATION_TIME_HOURS) * time.Hour),
			}

			if err := emailHash.Save(); err != nil {
				log.Printf("Failed to save email hash for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}

			// Generate magic link
			magicLink := utils.GenerateMagicLink(emailHash.Hash, appUrlApi)

			unsubscribeToken, err := utils.GenerateUnsubscribeToken(user.Email, models.EmailCategoryNotification)
			if err != nil {
				log.Printf("Failed to generate unsubscribe token for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}
			unsubscribeLink := utils.GenerateUnsubscribeLink(unsubscribeToken, appUrlApi)

			// Generate email content using daily auth template
			emailData := templates.LoginEmailData{
				Name:           user.FirstName,
				LoginURL:       magicLink,
				UnsubscribeURL: unsubscribeLink,
			}

			htmlContent, textContent, err := templates.GetDailyAuthEmailTemplate(emailData)
			if err != nil {
				log.Printf("Failed to generate email template for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}

			subject := "🙏 Daily Reminder - BTTB Spiritual Fitness Workout"
			// Send email in background
			SendEmailJobWithTemplate(user.Email, subject, textContent, htmlContent)
			emailsSent++
		}

		offset += batchSize
	}

	log.Printf("Daily user email job completed: %d emails sent, %d failed", emailsSent, emailsFailed)
	return nil
}

// ScheduleDailyUserEmail schedules the daily user email job to run at 9 AM UTC
func ScheduleDailyUserEmail(scheduler *Scheduler) error {
	// Run daily at 9 AM UTC (second minute hour day month weekday)
	return scheduler.AddJob("0 0 8 * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockDailyUserEmail, func() error {
			job := DailyUserEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Daily user email job failed: %v", err)
		}
	})
}

func ScheduleDailyUserEmailTest(scheduler *Scheduler) error {
	// Run once, 1 minute from now, then do nothing (for development/testing)
	runTime := time.Now().Add(1 * time.Minute)
	cronExpr := fmt.Sprintf("0 %d %d %d %d *", runTime.Minute(), runTime.Hour(), runTime.Day(), int(runTime.Month()))
	return scheduler.AddJob(cronExpr, func() {
		if err := WithPgAdvisoryLock(context.Background(), LockDailyUserEmail, func() error {
			job := DailyUserEmailJob{}
			return job.Execute()
		}); err != nil {
			log.Printf("Daily user email job failed: %v", err)
		}
	})
}
