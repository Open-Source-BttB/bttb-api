package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	surveymonkey "bttb/integrations/survey-monkey"
	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
)

// DailyUserEmailJob sends daily reminder emails to all users
type DailyUserEmailJob struct{}

const acquisitionSourceSurveyMonkey = "survey_monkey"
const recommendationsRedirectPath = "/survey-recommendations"

var (
	listUsersBatchFn                          = models.ListUsersBatch
	loadEmailUnsubscribedCategoryMapForUsers = models.LoadEmailUnsubscribedCategoryMapForUsers
	getSurveyResponseContextByEmailsFn        = smmodels.GetSurveyResponseContextByEmails
	listSurveyResponsesNewCandidatesFn        = smmodels.ListSurveyResponsesNewCandidates
	generateHashFn                            = utils.GenerateHash
	saveEmailHashFn                           = func(emailHash *models.EmailHash) error { return emailHash.Save() }
	generateUnsubscribeTokenFn                = utils.GenerateUnsubscribeToken
	generateMagicLinkFn                       = utils.GenerateMagicLink
	generateMagicLinkWithRedirectFn           = utils.GenerateMagicLinkWithRedirect
	generateUnsubscribeLinkFn                 = utils.GenerateUnsubscribeLink
	getDailyAuthEmailTemplateFn               = templates.GetDailyAuthEmailTemplate
	getNewUserEmailTemplateFn                 = surveymonkey.GetNewUserEmailTemplate
	sendEmailJobWithTemplateFn                = SendEmailJobWithTemplate
)

// Execute implements the Job interface for DailyUserEmailJob
func (j DailyUserEmailJob) Execute() error {
	log.Println("Starting daily user email job...")

	appUrlApi := utils.GetEnv("APP_URL_API", "")
	if appUrlApi == "" {
		log.Println("APP_URL_API environment variable not set, skipping daily user emails")
		return nil
	}

	const batchSize = 500
	offset := 0
	emailsSent := 0
	emailsFailed := 0

	for {
		users, err := listUsersBatchFn(batchSize, offset)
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

		unsubscribedMap, err := loadEmailUnsubscribedCategoryMapForUsers(userIDs)
		if err != nil {
			log.Printf("Failed to load unsubscribe preferences: %v", err)
			return err
		}

		eligibleUsers := make([]models.User, 0, len(users))
		eligibleEmails := make([]string, 0, len(users))
		for _, user := range users {
			if userCategories, ok := unsubscribedMap[user.ID]; ok {
				if _, found := userCategories[models.EmailCategoryNotification]; found {
					continue
				}
			}
			eligibleUsers = append(eligibleUsers, user)
			eligibleEmails = append(eligibleEmails, user.Email)
		}

		batchSurveyDetails := make(map[string]smmodels.SurveyResponseCandidate)
		if len(eligibleEmails) > 0 {
			batchSurveyDetails, err = getSurveyResponseContextByEmailsFn(eligibleEmails)
			if err != nil {
				log.Printf("SurveyMonkey batch candidates query failed: %v", err)
				return err
			}
		}

		for _, user := range eligibleUsers {
			log.Printf("Processing user %s", user.Email)
			userEmail := strings.ToLower(strings.TrimSpace(user.Email))
			detail, hadSurveyResponse := batchSurveyDetails[userEmail]

			// Generate magic link for this user
			hash, err := generateHashFn(32)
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
				capturedAt := ""
				if !detail.CapturedAt.IsZero() {
					capturedAt = detail.CapturedAt.UTC().Format(time.RFC3339)
				}
				emailHash.AcquisitionMetadata = buildSurveyMonkeyAcquisitionMetadata(detail.SurveyID, detail.SurveyName, capturedAt)
			}

			if err := saveEmailHashFn(&emailHash); err != nil {
				log.Printf("Failed to save email hash for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}

			// Generate magic link
			magicLink := generateMagicLinkFn(emailHash.Hash, appUrlApi)

			unsubscribeToken, err := generateUnsubscribeTokenFn(user.Email, models.EmailCategoryNotification)
			if err != nil {
				log.Printf("Failed to generate unsubscribe token for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}
			unsubscribeLink := generateUnsubscribeLinkFn(unsubscribeToken, appUrlApi)
			recommendationsURL := ""
			if hadSurveyResponse {
				recommendationsURL = generateMagicLinkWithRedirectFn(emailHash.Hash, appUrlApi, recommendationsRedirectPath)
			}

			// Generate email content using daily auth template
			emailData := templates.LoginEmailData{
				Name:               user.FirstName,
				LoginURL:           magicLink,
				UnsubscribeURL:     unsubscribeLink,
				RecommendationsURL: recommendationsURL,
			}

			htmlContent, textContent, err := getDailyAuthEmailTemplateFn(emailData)
			if err != nil {
				log.Printf("Failed to generate email template for user %s: %v", user.Email, err)
				emailsFailed++
				continue
			}

			log.Printf("Sending email to %s", user.Email)

			subject := "🙏 Daily Reminder - BTTB Spiritual Fitness Workout"
			// Send email in background
			sendEmailJobWithTemplateFn(user.Email, subject, textContent, htmlContent)
			emailsSent++
		}

		offset += batchSize
	}

	newUsersOffset := 0
	for {
		newUserCandidates, err := listSurveyResponsesNewCandidatesFn(batchSize, newUsersOffset)
		if err != nil {
			log.Printf("SurveyMonkey new-user candidates query failed: %v", err)
			return err
		}
		if len(newUserCandidates) == 0 {
			break
		}

		remaining := make([]string, 0, len(newUserCandidates))
		remainingDetails := make(map[string]smmodels.SurveyResponseCandidate, len(newUserCandidates))
		for _, c := range newUserCandidates {
			email := strings.ToLower(strings.TrimSpace(c.Email))
			if email == "" {
				continue
			}
			remaining = append(remaining, email)
			remainingDetails[email] = c
		}
		if len(remaining) > 0 {
			emailsSent++
			sendSurveyMonkeyNewUserEmails(appUrlApi, remaining, remainingDetails)
		}

		newUsersOffset += batchSize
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

func sendSurveyMonkeyNewUserEmails(appUrlApi string, candidates []string, candidateDetails map[string]smmodels.SurveyResponseCandidate) {
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		hash, err := generateHashFn(32)
		if err != nil {
			log.Printf("SurveyMonkey: failed to generate hash for %s: %v", candidate, err)
			continue
		}
		normalizedEmail := strings.ToLower(strings.TrimSpace(candidate))
		detail := candidateDetails[normalizedEmail]
		capturedAt := ""
		if !detail.CapturedAt.IsZero() {
			capturedAt = detail.CapturedAt.UTC().Format(time.RFC3339)
		}
		source := acquisitionSourceSurveyMonkey
		emailHash := models.EmailHash{
			Email:               candidate,
			Hash:                hash,
			ExpiresAt:           time.Now().Add(time.Duration(templates.EXPIRATION_TIME_HOURS) * time.Hour),
			AcquisitionSource:   &source,
			AcquisitionMetadata: buildSurveyMonkeyAcquisitionMetadata(detail.SurveyID, detail.SurveyName, capturedAt),
		}
		if err := saveEmailHashFn(&emailHash); err != nil {
			log.Printf("SurveyMonkey: failed to save email hash for %s: %v", candidate, err)
			continue
		}
		recommendationsURL := generateMagicLinkWithRedirectFn(emailHash.Hash, appUrlApi, recommendationsRedirectPath)

		unsubscribeToken, err := generateUnsubscribeTokenFn(candidate, models.EmailCategoryNotification)
		if err != nil {
			log.Printf("SurveyMonkey: failed to generate unsubscribe token for %s: %v", candidate, err)
			continue
		}
		unsubscribeLink := generateUnsubscribeLinkFn(unsubscribeToken, appUrlApi)
		emailData := surveymonkey.NewUserEmailData{
			Email:              candidate,
			RecommendationsURL: recommendationsURL,
			UnsubscribeURL:     unsubscribeLink,
		}
		htmlContent, textContent, err := getNewUserEmailTemplateFn(emailData)
		if err != nil {
			log.Printf("SurveyMonkey: failed to render new user email for %s: %v", candidate, err)
			continue
		}
		subject := "Survey Results Analysis"
		sendEmailJobWithTemplateFn(candidate, subject, textContent, htmlContent)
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
