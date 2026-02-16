package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	surveymonkey "bttb/integrations/survey-monkey"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
)

// DailyUserEmailJob sends daily reminder emails to all users
type DailyUserEmailJob struct{}

const acquisitionSourceSurveyMonkey = "survey_monkey"
const recommendationsRedirectPath = "/survey-recommendations"

// Execute implements the Job interface for DailyUserEmailJob
func (j DailyUserEmailJob) Execute() error {
	log.Println("Starting daily user email job...")

	appUrlApi := utils.GetEnv("APP_URL_API", "")
	if appUrlApi == "" {
		log.Println("APP_URL_API environment variable not set, skipping daily user emails")
		return nil
	}

	syncResult := surveymonkey.SyncResult{}

	inputSurveyID := utils.GetEnv("SURVEYMONKEY_SURVEY_ID", "526365281")
	var err error
	syncResult, err = surveymonkey.ProcessRecentResponses(context.Background(), inputSurveyID, time.Now().Add(-1000*time.Hour))
	if err != nil {
		log.Printf("SurveyMonkey sync failed: %v", err)
	}
	candidateEmails := make(map[string]bool, len(syncResult.NewUserEmailCandidates))
	for _, email := range syncResult.NewUserEmailCandidates {
		normalized := strings.ToLower(strings.TrimSpace(email))
		if normalized != "" {
			candidateEmails[normalized] = true
		}
	}

	// // For test purposes, use hardcoded list - do not call ProcessRecentResponses (no API call)
	// candidateEmails := map[string]bool{
	// 	"j@rallysite.com": true,
	// 	"m@test.dev":      true,
	// }

	log.Printf("Got %d candidate emails for daily email job", len(candidateEmails))
	for email := range candidateEmails {
		log.Printf("Candidate email %s", email)
	}
	surveyID := strings.TrimSpace(syncResult.SurveyID)
	surveyName := strings.TrimSpace(syncResult.SurveyName)

	const batchSize = 500
	offset := 0
	emailsSent := 0
	emailsFailed := 0

	for {
		users, err := models.ListUsersBatch(batchSize, offset)
		log.Printf("Got %d users for daily email job", len(users))
		for _, user := range users {
			log.Printf("User %s", user.Email)
		}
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
			log.Printf("Processing user %s", user.Email)
			userEmail := strings.ToLower(strings.TrimSpace(user.Email))
			_, hadSurveyResponse := candidateEmails[userEmail]
			if hadSurveyResponse {
				// Mark as processed by a registered user so it won't be treated as a new user later.
				delete(candidateEmails, userEmail)
			}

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
			if hadSurveyResponse {
				source := acquisitionSourceSurveyMonkey
				emailHash.AcquisitionSource = &source
				capturedAt := strings.TrimSpace(syncResult.CandidateCapturedAt[userEmail])
				emailHash.AcquisitionMetadata = buildSurveyMonkeyAcquisitionMetadata(surveyID, surveyName, capturedAt)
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
			recommendationsURL := ""
			if hadSurveyResponse {
				recommendationsURL = utils.GenerateMagicLinkWithRedirect(emailHash.Hash, appUrlApi, recommendationsRedirectPath)
			}

			// Generate email content using daily auth template
			emailData := templates.LoginEmailData{
				Name:               user.FirstName,
				LoginURL:           magicLink,
				UnsubscribeURL:     unsubscribeLink,
				RecommendationsURL: recommendationsURL,
			}

			htmlContent, textContent, err := templates.GetDailyAuthEmailTemplate(emailData)
			if err != nil {
				log.Printf("Failed to generate email template for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}

			log.Printf("Sending email to %s", user.Email)

			subject := "🙏 Daily Reminder - BTTB Spiritual Fitness Workout"
			// Send email in background
			SendEmailJobWithTemplate(user.Email, subject, textContent, htmlContent)
			emailsSent++
		}

		offset += batchSize
	}

	if len(candidateEmails) > 0 {
		remaining := make([]string, 0, len(candidateEmails))
		for email := range candidateEmails {
			remaining = append(remaining, email)
		}
		emailsSent++
		sendSurveyMonkeyNewUserEmails(appUrlApi, remaining, surveyID, surveyName, syncResult.CandidateCapturedAt)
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

func sendSurveyMonkeyNewUserEmails(appUrlApi string, candidates []string, surveyID string, surveyName string, candidateCapturedAt map[string]string) {
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		hash, err := utils.GenerateHash(32)
		if err != nil {
			log.Printf("SurveyMonkey: failed to generate hash for %s: %v", candidate, err)
			continue
		}
		normalizedEmail := strings.ToLower(strings.TrimSpace(candidate))
		capturedAt := strings.TrimSpace(candidateCapturedAt[normalizedEmail])
		source := acquisitionSourceSurveyMonkey
		emailHash := models.EmailHash{
			Email:               candidate,
			Hash:                hash,
			ExpiresAt:           time.Now().Add(time.Duration(templates.EXPIRATION_TIME_HOURS) * time.Hour),
			AcquisitionSource:   &source,
			AcquisitionMetadata: buildSurveyMonkeyAcquisitionMetadata(surveyID, surveyName, capturedAt),
		}
		if err := emailHash.Save(); err != nil {
			log.Printf("SurveyMonkey: failed to save email hash for %s: %v", candidate, err)
			continue
		}
		recommendationsURL := utils.GenerateMagicLinkWithRedirect(emailHash.Hash, appUrlApi, recommendationsRedirectPath)

		unsubscribeToken, err := utils.GenerateUnsubscribeToken(candidate, models.EmailCategoryNotification)
		if err != nil {
			log.Printf("SurveyMonkey: failed to generate unsubscribe token for %s: %v", candidate, err)
			continue
		}
		unsubscribeLink := utils.GenerateUnsubscribeLink(unsubscribeToken, appUrlApi)
		emailData := surveymonkey.NewUserEmailData{
			Email:              candidate,
			RecommendationsURL: recommendationsURL,
			UnsubscribeURL:     unsubscribeLink,
		}
		htmlContent, textContent, err := surveymonkey.GetNewUserEmailTemplate(emailData)
		if err != nil {
			log.Printf("SurveyMonkey: failed to render new user email for %s: %v", candidate, err)
			continue
		}
		subject := "Your recommendations are ready"
		SendEmailJobWithTemplate(candidate, subject, textContent, htmlContent)
	}
}

func buildSurveyMonkeyAcquisitionMetadata(surveyID string, surveyName string, capturedAt string) json.RawMessage {
	payload := map[string]string{}
	if strings.TrimSpace(surveyID) != "" {
		payload["survey_id"] = strings.TrimSpace(surveyID)
	}
	if strings.TrimSpace(surveyName) != "" {
		payload["survey_name"] = strings.TrimSpace(surveyName)
	}
	if strings.TrimSpace(capturedAt) != "" {
		payload["captured_at"] = strings.TrimSpace(capturedAt)
	}
	if len(payload) == 0 {
		return nil
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return raw
}
