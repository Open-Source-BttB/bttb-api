package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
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
	listUsersBatchFn                         = models.ListUsersBatch
	loadEmailUnsubscribedCategoryMapForUsers = models.LoadEmailUnsubscribedCategoryMapForUsers
	getSurveyResponsesByEmailsFn             = smmodels.GetSurveyResponsesByEmails
	listSurveyResponsesNewCandidatesAllFn    = smmodels.ListSurveyResponsesNewCandidatesAll
	listSurveyAgentLinksBySurveyIDsFn        = smmodels.ListSurveyAgentLinksBySurveyIDs
	getUserByEmailFn                         = models.GetUserByEmail
	saveUserFn                               = func(u *models.User) error { return u.Save() }
	generateHashFn                           = utils.GenerateHash
	saveEmailHashFn                          = func(emailHash *models.EmailHash) error { return emailHash.Save() }
	generateUnsubscribeTokenFn               = utils.GenerateUnsubscribeToken
	generateMagicLinkFn                      = utils.GenerateMagicLink
	generateMagicLinkWithRedirectFn          = utils.GenerateMagicLinkWithRedirect
	generateUnsubscribeLinkFn                = utils.GenerateUnsubscribeLink
	getDailyAuthEmailTemplateFn              = templates.GetDailyAuthEmailTemplate
	getNewUserEmailTemplateFn                = surveymonkey.GetNewUserEmailTemplate
	sendEmailJobWithTemplateFn               = SendEmailJobWithTemplate
	listAgentsFilteredFn                     = models.ListAgentsFiltered
	getAgentInteractionsForUserFn            = models.GetAgentInteractionsForUser
	hasActiveDailyEmailCampaignForDayFn      = models.HasActiveDailyEmailCampaignForDay
)

// Execute runs the daily email job: confirmed users first (daily reminder), then new candidates (new-user email until they confirm).
//
// Behavior: this is the *default* daily email. It runs every day UNLESS an admin email
// campaign is flagged as the daily one AND that campaign's schedule fires today. A
// daily-flagged campaign with a recurring schedule may not cover every weekday; on the
// days it does not cover, the legacy default daily email runs as fallback.
func (j DailyUserEmailJob) Execute() error {
	log.Println("Starting daily user email job...")

	now := time.Now().UTC()
	campaignCoversToday, err := hasActiveDailyEmailCampaignForDayFn(context.Background(), now)
	if err != nil {
		log.Printf("Daily user email: failed to check for campaign-flagged daily email: %v", err)
		return err
	}
	if campaignCoversToday {
		log.Println("Daily user email: a campaign flagged as daily fires today; skipping legacy default daily email.")
		return nil
	}

	appUrlApi := utils.GetEnv("APP_URL_API", "")
	if appUrlApi == "" {
		log.Println("APP_URL_API environment variable not set, skipping daily user emails")
		return nil
	}

	const batchSize = 500
	var totalSent, totalFailed int

	for offset := 0; ; offset += batchSize {
		sent, failed, n, err := processConfirmedUsersBatch(appUrlApi, offset, batchSize)
		if err != nil {
			return err
		}
		totalSent += sent
		totalFailed += failed
		if n == 0 {
			break
		}
	}

	for newOffset := 0; ; newOffset += batchSize {
		sent, n, err := processNewCandidatesBatch(appUrlApi, newOffset, batchSize)
		if err != nil {
			return err
		}
		totalSent += sent
		if n == 0 {
			break
		}
	}

	log.Printf("Daily user email job completed: %d emails sent, %d failed", totalSent, totalFailed)
	return nil
}

// processConfirmedUsersBatch lists confirmed users for the batch, filters by unsubscribe prefs,
// loads survey details and agent links, and sends daily reminder emails. Returns sent, failed, userCount, err.
func processConfirmedUsersBatch(appUrlApi string, offset, batchSize int) (sent, failed, userCount int, err error) {
	users, err := listUsersBatchFn(batchSize, offset)
	if err != nil {
		log.Printf("Failed to get users for daily email job: %v", err)
		return 0, 0, 0, err
	}
	if len(users) == 0 {
		return 0, 0, 0, nil
	}
	userCount = len(users)

	userIDs := make([]string, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.ID)
	}
	unsubscribedMap, err := loadEmailUnsubscribedCategoryMapForUsers(userIDs)
	if err != nil {
		log.Printf("Failed to load unsubscribe preferences: %v", err)
		return 0, 0, userCount, err
	}

	eligibleUsers := make([]models.User, 0, len(users))
	eligibleEmails := make([]string, 0, len(users))
	for _, u := range users {
		if cats, ok := unsubscribedMap[u.ID]; ok {
			if _, found := cats[models.EmailCategoryNotification]; found {
				continue
			}
		}
		eligibleUsers = append(eligibleUsers, u)
		eligibleEmails = append(eligibleEmails, u.Email)
	}
	if len(eligibleUsers) == 0 {
		return 0, 0, userCount, nil
	}

	batchSurveyDetails, err := getSurveyResponsesByEmailsFn(eligibleEmails)
	if err != nil {
		log.Printf("SurveyMonkey batch responses query failed: %v", err)
		return 0, 0, userCount, err
	}
	surveyIDs := uniqueSurveyIDsFromResponseGroups(batchSurveyDetails)
	surveyAgentLinks := map[string][]smmodels.SurveyAgentLink{}
	if len(surveyIDs) > 0 {
		surveyAgentLinks, err = listSurveyAgentLinksBySurveyIDsFn(surveyIDs)
		if err != nil {
			log.Printf("SurveyMonkey survey-agent links query failed: %v", err)
			return 0, 0, userCount, err
		}
	}

	for _, user := range eligibleUsers {
		s, f := sendDailyEmailForConfirmedUser(appUrlApi, user, batchSurveyDetails, surveyAgentLinks)
		sent += s
		failed += f
	}
	return sent, failed, userCount, nil
}

// sendDailyEmailForConfirmedUser sends one daily reminder email for a confirmed user. Returns 1,0 on success or 0,1 on failure.
func sendDailyEmailForConfirmedUser(appUrlApi string, user models.User, batchSurveyDetails map[string][]smmodels.SurveyResponseCandidate, surveyAgentLinks map[string][]smmodels.SurveyAgentLink) (sent, failed int) {
	userEmail := strings.ToLower(strings.TrimSpace(user.Email))
	details := batchSurveyDetails[userEmail]

	myAgents, interactedAgents := fetchUserAgents(user.ID)

	hash, err := generateHashFn(32)
	if err != nil {
		log.Printf("Failed to generate hash for user %s: %v", user.Email, err)
		return 0, 1
	}
	emailHash := models.EmailHash{
		Email:     user.Email,
		Hash:      hash,
		ExpiresAt: time.Now().Add(time.Duration(templates.EXPIRATION_TIME_HOURS) * time.Hour),
	}
	recommendationLinks := buildRecommendationLinks(emailHash.Hash, appUrlApi, details, surveyAgentLinks)
	hadSurveyResponse := len(recommendationLinks) > 0
	if hadSurveyResponse {
		source := acquisitionSourceSurveyMonkey
		emailHash.AcquisitionSource = &source
		capturedAt := ""
		if len(details) > 0 {
			first := details[0]
			if !first.CapturedAt.IsZero() {
				capturedAt = first.CapturedAt.UTC().Format(time.RFC3339)
			}
			if len(recommendationLinks) > 0 {
				emailHash.AcquisitionMetadata = buildSurveyMonkeyAcquisitionMetadata(first.SurveyID, first.ResponseID, first.SurveyName, recommendationLinks[0].AgentID, capturedAt)
			}
		}
	}
	if err := saveEmailHashFn(&emailHash); err != nil {
		log.Printf("Failed to save email hash for user %s: %v", user.Email, err)
		return 0, 1
	}
	magicLink := generateMagicLinkFn(emailHash.Hash, appUrlApi)
	unsubscribeToken, err := generateUnsubscribeTokenFn(user.Email, models.EmailCategoryNotification)
	if err != nil {
		log.Printf("Failed to generate unsubscribe token for user %s: %v", user.Email, err)
		return 0, 1
	}
	unsubscribeLink := generateUnsubscribeLinkFn(unsubscribeToken, appUrlApi)
	templateLinks := make([]templates.RecommendationLink, 0, len(recommendationLinks))
	for _, link := range recommendationLinks {
		templateLinks = append(templateLinks, templates.RecommendationLink{Label: link.Label, URL: link.URL})
	}

	myAgentLinks := buildAgentTemplateLinks(emailHash.Hash, appUrlApi, myAgents)
	interactedAgentLinks := buildInteractedAgentTemplateLinks(emailHash.Hash, appUrlApi, interactedAgents)

	emailData := templates.LoginEmailData{
		Name:                 user.FirstName,
		LoginURL:             magicLink,
		UnsubscribeURL:       unsubscribeLink,
		RecommendationLinks:  templateLinks,
		MyAgentLinks:         myAgentLinks,
		InteractedAgentLinks: interactedAgentLinks,
	}
	htmlContent, textContent, err := getDailyAuthEmailTemplateFn(emailData)
	if err != nil {
		log.Printf("Failed to generate email template for user %s: %v", user.Email, err)
		return 0, 1
	}
	log.Printf("Sending email to %s", user.Email)
	profile := utils.CurrentSiteProfile()
	subject := profile.DailyEmailSubject
	if subject == "" {
		subject = "Daily Reminder - Please check your account"
	}
	sendEmailJobWithTemplateFn(user.Email, subject, textContent, htmlContent)
	return 1, 0
}

// processNewCandidatesBatch lists emails that have survey responses but no user or unconfirmed user,
// ensures pending user records, and sends new-user emails. Returns sent count, candidate count, err.
func processNewCandidatesBatch(appUrlApi string, offset, batchSize int) (sent, candidateCount int, err error) {
	candidates, err := listSurveyResponsesNewCandidatesAllFn(batchSize, offset)
	if err != nil {
		log.Printf("SurveyMonkey new-user candidates query failed: %v", err)
		return 0, 0, err
	}
	if len(candidates) == 0 {
		return 0, 0, nil
	}
	candidateCount = len(candidates)

	emails := make([]string, 0, len(candidates))
	detailsByEmail := make(map[string][]smmodels.SurveyResponseCandidate)
	for _, c := range candidates {
		email := strings.ToLower(strings.TrimSpace(c.Email))
		if email == "" {
			continue
		}
		if _, exists := detailsByEmail[email]; !exists {
			emails = append(emails, email)
		}
		detailsByEmail[email] = append(detailsByEmail[email], c)
	}
	if len(emails) == 0 {
		return 0, candidateCount, nil
	}

	surveyIDs := uniqueSurveyIDsFromResponseGroups(detailsByEmail)
	surveyAgentLinks := map[string][]smmodels.SurveyAgentLink{}
	if len(surveyIDs) > 0 {
		surveyAgentLinks, err = listSurveyAgentLinksBySurveyIDsFn(surveyIDs)
		if err != nil {
			log.Printf("SurveyMonkey survey-agent links query failed (new candidates): %v", err)
			return 0, candidateCount, err
		}
	}
	for _, email := range emails {
		if err := ensurePendingSurveyUser(email, detailsByEmail[email]); err != nil {
			log.Printf("SurveyMonkey: failed to ensure pending user for %s: %v", email, err)
		}
	}
	return sendSurveyMonkeyNewUserEmails(appUrlApi, emails, detailsByEmail, surveyAgentLinks), candidateCount, nil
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

type recommendationLinkWithAgent struct {
	Label      string
	URL        string
	AgentID    string
	SurveyID   string
	ResponseID string
}

func uniqueSurveyIDsFromResponseGroups(groups map[string][]smmodels.SurveyResponseCandidate) []string {
	seen := map[string]bool{}
	ids := make([]string, 0)
	for _, responses := range groups {
		for _, response := range responses {
			surveyID := strings.TrimSpace(response.SurveyID)
			if surveyID == "" || seen[surveyID] {
				continue
			}
			seen[surveyID] = true
			ids = append(ids, surveyID)
		}
	}
	return ids
}

func buildRecommendationLinks(hash string, appUrlApi string, details []smmodels.SurveyResponseCandidate, surveyAgentLinks map[string][]smmodels.SurveyAgentLink) []recommendationLinkWithAgent {
	links := make([]recommendationLinkWithAgent, 0)
	for _, detail := range details {
		agentLinks := surveyAgentLinks[detail.SurveyID]
		for _, agentLink := range agentLinks {
			label := strings.TrimSpace(agentLink.ButtonLabel)
			if label == "" {
				label = "View Results"
			}
			redirectPath := buildRecommendationsRedirectPath(agentLink.AgentID)
			links = append(links, recommendationLinkWithAgent{
				Label:      label,
				URL:        generateMagicLinkWithRedirectFn(hash, appUrlApi, redirectPath),
				AgentID:    agentLink.AgentID,
				SurveyID:   detail.SurveyID,
				ResponseID: detail.ResponseID,
			})
		}
	}
	return links
}

func buildRecommendationsRedirectPath(agentID string) string {
	values := url.Values{}
	if strings.TrimSpace(agentID) != "" {
		values.Set("agent_id", strings.TrimSpace(agentID))
	}
	query := values.Encode()
	if query == "" {
		return recommendationsRedirectPath
	}
	return recommendationsRedirectPath + "?" + query
}

func ensurePendingSurveyUser(email string, details []smmodels.SurveyResponseCandidate) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil
	}
	if _, err := getUserByEmailFn(email); err == nil {
		return nil
	} else if err != sql.ErrNoRows {
		return err
	}

	var acquisitionMetadata json.RawMessage
	if len(details) > 0 {
		first := details[0]
		capturedAt := ""
		if !first.CapturedAt.IsZero() {
			capturedAt = first.CapturedAt.UTC().Format(time.RFC3339)
		}
		acquisitionMetadata = buildSurveyMonkeyAcquisitionMetadata(first.SurveyID, first.ResponseID, first.SurveyName, "", capturedAt)
	}
	source := acquisitionSourceSurveyMonkey
	user := &models.User{
		Email:               email,
		FirstName:           "",
		LastName:            "",
		AcquisitionSource:   &source,
		AcquisitionMetadata: acquisitionMetadata,
		ConfirmedAt:         nil,
	}
	return saveUserFn(user)
}

func sendSurveyMonkeyNewUserEmails(appUrlApi string, candidates []string, candidateDetails map[string][]smmodels.SurveyResponseCandidate, surveyAgentLinks map[string][]smmodels.SurveyAgentLink) int {
	sentCount := 0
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
		details := candidateDetails[normalizedEmail]
		recommendationLinks := buildRecommendationLinks(hash, appUrlApi, details, surveyAgentLinks)
		if len(recommendationLinks) == 0 {
			continue
		}
		detail := details[0]
		firstLink := recommendationLinks[0]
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
			AcquisitionMetadata: buildSurveyMonkeyAcquisitionMetadata(detail.SurveyID, detail.ResponseID, detail.SurveyName, firstLink.AgentID, capturedAt),
		}
		if err := saveEmailHashFn(&emailHash); err != nil {
			log.Printf("SurveyMonkey: failed to save email hash for %s: %v", candidate, err)
			continue
		}
		unsubscribeToken, err := generateUnsubscribeTokenFn(candidate, models.EmailCategoryNotification)
		if err != nil {
			log.Printf("SurveyMonkey: failed to generate unsubscribe token for %s: %v", candidate, err)
			continue
		}
		unsubscribeLink := generateUnsubscribeLinkFn(unsubscribeToken, appUrlApi)
		templateLinks := make([]surveymonkey.RecommendationLink, 0, len(recommendationLinks))
		for _, link := range recommendationLinks {
			templateLinks = append(templateLinks, surveymonkey.RecommendationLink{
				Label: link.Label,
				URL:   link.URL,
			})
		}
		emailData := surveymonkey.NewUserEmailData{
			Email:               candidate,
			RecommendationLinks: templateLinks,
			UnsubscribeURL:      unsubscribeLink,
		}
		htmlContent, textContent, err := getNewUserEmailTemplateFn(emailData)
		if err != nil {
			log.Printf("SurveyMonkey: failed to render new user email for %s: %v", candidate, err)
			continue
		}
		subject := "Survey Results Analysis"
		sendEmailJobWithTemplateFn(candidate, subject, textContent, htmlContent)
		sentCount++
	}
	return sentCount
}

func fetchUserAgents(userID string) (myAgents []models.Agent, interacted []models.AgentInteraction) {
	own, err := listAgentsFilteredFn(userID, false, false, true, false, 50)
	if err != nil {
		log.Printf("Failed to fetch own agents for user %s: %v", userID, err)
		own = nil
	}

	ownIDs := make([]string, 0, len(own))
	for _, a := range own {
		ownIDs = append(ownIDs, a.ID)
	}

	ia, err := getAgentInteractionsForUserFn(userID, ownIDs)
	if err != nil {
		log.Printf("Failed to fetch agent interactions for user %s: %v", userID, err)
		ia = nil
	}
	return own, ia
}

func buildAgentRedirectPath(agentID string) string {
	id := strings.TrimSpace(agentID)
	if id == "" {
		return "/agents"
	}
	return "/agents/" + url.PathEscape(id)
}

func buildAgentTemplateLinks(hash string, appUrlApi string, agents []models.Agent) []templates.AgentLink {
	links := make([]templates.AgentLink, 0, len(agents))
	for _, a := range agents {
		redirectPath := buildAgentRedirectPath(a.ID)
		links = append(links, templates.AgentLink{
			Name: a.Name,
			URL:  generateMagicLinkWithRedirectFn(hash, appUrlApi, redirectPath),
		})
	}
	return links
}

func buildInteractedAgentTemplateLinks(hash string, appUrlApi string, interactions []models.AgentInteraction) []templates.AgentLink {
	links := make([]templates.AgentLink, 0, len(interactions))
	for _, ia := range interactions {
		redirectPath := buildAgentRedirectPath(ia.Agent.ID)
		links = append(links, templates.AgentLink{
			Name: ia.Agent.Name,
			URL:  generateMagicLinkWithRedirectFn(hash, appUrlApi, redirectPath),
		})
	}
	return links
}

func buildSurveyMonkeyAcquisitionMetadata(surveyID string, responseID string, surveyName string, agentID string, capturedAt string) json.RawMessage {
	payload := map[string]string{}
	if strings.TrimSpace(surveyID) != "" {
		payload["survey_id"] = strings.TrimSpace(surveyID)
	}
	if strings.TrimSpace(responseID) != "" {
		payload["response_id"] = strings.TrimSpace(responseID)
	}
	if strings.TrimSpace(surveyName) != "" {
		payload["survey_name"] = strings.TrimSpace(surveyName)
	}
	if strings.TrimSpace(agentID) != "" {
		payload["agent_id"] = strings.TrimSpace(agentID)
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
