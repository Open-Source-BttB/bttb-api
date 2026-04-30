package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	surveymonkey "bttb/integrations/survey-monkey"
	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/models"
	"bttb/templates"
)

type sentEmail struct {
	to      string
	subject string
	text    string
	html    string
}

func restoreDailyUserEmailDeps() func() {
	prevListUsersBatchFn := listUsersBatchFn
	prevLoadUnsubscribedFn := loadEmailUnsubscribedCategoryMapForUsers
	prevGetSurveyResponsesFn := getSurveyResponsesByEmailsFn
	prevListNewCandidatesFn := listSurveyResponsesNewCandidatesAllFn
	prevListAgentLinksFn := listSurveyAgentLinksBySurveyIDsFn
	prevGetUserByEmailFn := getUserByEmailFn
	prevSaveUserFn := saveUserFn
	prevGenerateHashFn := generateHashFn
	prevSaveEmailHashFn := saveEmailHashFn
	prevGenerateUnsubscribeTokenFn := generateUnsubscribeTokenFn
	prevGenerateMagicLinkFn := generateMagicLinkFn
	prevGenerateMagicLinkWithRedirectFn := generateMagicLinkWithRedirectFn
	prevGenerateUnsubscribeLinkFn := generateUnsubscribeLinkFn
	prevGetDailyTemplateFn := getDailyAuthEmailTemplateFn
	prevGetNewUserTemplateFn := getNewUserEmailTemplateFn
	prevSendEmailFn := sendEmailJobWithTemplateFn
	prevListAgentsFilteredFn := listAgentsFilteredFn
	prevGetAgentInteractionsForUserFn := getAgentInteractionsForUserFn
	prevHasActiveDailyEmailCampaignForDayFn := hasActiveDailyEmailCampaignForDayFn

	return func() {
		listUsersBatchFn = prevListUsersBatchFn
		loadEmailUnsubscribedCategoryMapForUsers = prevLoadUnsubscribedFn
		getSurveyResponsesByEmailsFn = prevGetSurveyResponsesFn
		listSurveyResponsesNewCandidatesAllFn = prevListNewCandidatesFn
		listSurveyAgentLinksBySurveyIDsFn = prevListAgentLinksFn
		getUserByEmailFn = prevGetUserByEmailFn
		saveUserFn = prevSaveUserFn
		generateHashFn = prevGenerateHashFn
		saveEmailHashFn = prevSaveEmailHashFn
		generateUnsubscribeTokenFn = prevGenerateUnsubscribeTokenFn
		generateMagicLinkFn = prevGenerateMagicLinkFn
		generateMagicLinkWithRedirectFn = prevGenerateMagicLinkWithRedirectFn
		generateUnsubscribeLinkFn = prevGenerateUnsubscribeLinkFn
		getDailyAuthEmailTemplateFn = prevGetDailyTemplateFn
		getNewUserEmailTemplateFn = prevGetNewUserTemplateFn
		sendEmailJobWithTemplateFn = prevSendEmailFn
		listAgentsFilteredFn = prevListAgentsFilteredFn
		getAgentInteractionsForUserFn = prevGetAgentInteractionsForUserFn
		hasActiveDailyEmailCampaignForDayFn = prevHasActiveDailyEmailCampaignForDayFn
	}
}

func TestDailyUserEmailJob_SurveyMonkeyAndDailyFlows(t *testing.T) {
	t.Setenv("APP_URL_API", "https://api.test")
	t.Cleanup(restoreDailyUserEmailDeps())

	hasActiveDailyEmailCampaignForDayFn = func(ctx context.Context, now time.Time) (bool, error) { return false, nil }

	smUser := models.User{
		ID:        "u-sm",
		Email:     "sm-user@example.com",
		FirstName: "SurveyUser",
	}
	regularUser := models.User{
		ID:        "u-regular",
		Email:     "regular-user@example.com",
		FirstName: "RegularUser",
	}
	newCandidateEmail := "new-candidate@example.com"

	var sent []sentEmail
	savedByEmail := map[string]int{}
	hashCounter := 0
	newCandidatesCallCount := 0

	listUsersBatchFn = func(limit int, offset int) ([]models.User, error) {
		if offset == 0 {
			return []models.User{smUser, regularUser}, nil
		}
		return []models.User{}, nil
	}
	loadEmailUnsubscribedCategoryMapForUsers = func(userIDs []string) (map[string]map[string]struct{}, error) {
		return map[string]map[string]struct{}{}, nil
	}
	getSurveyResponsesByEmailsFn = func(emails []string) (map[string][]smmodels.SurveyResponseCandidate, error) {
		got := map[string]struct{}{}
		for _, email := range emails {
			got[strings.ToLower(strings.TrimSpace(email))] = struct{}{}
		}
		if _, ok := got["sm-user@example.com"]; !ok {
			t.Fatalf("expected sm-user email in context query, got: %v", emails)
		}
		if _, ok := got["regular-user@example.com"]; !ok {
			t.Fatalf("expected regular-user email in context query, got: %v", emails)
		}
		return map[string][]smmodels.SurveyResponseCandidate{
			"sm-user@example.com": {{
				Email:      "sm-user@example.com",
				SurveyID:   "survey-1",
				ResponseID: "resp-1",
				SurveyName: "Discipleship Survey",
				CapturedAt: time.Date(2026, 2, 16, 8, 0, 0, 0, time.UTC),
			}},
		}, nil
	}
	listSurveyResponsesNewCandidatesAllFn = func(limit int, offset int) ([]smmodels.SurveyResponseCandidate, error) {
		newCandidatesCallCount++
		// First run: return candidate on first page, then stop.
		// Second run ("next day"): return empty immediately, simulating filter by email_hashes.
		if newCandidatesCallCount == 1 && offset == 0 {
			return []smmodels.SurveyResponseCandidate{
				{
					Email:      newCandidateEmail,
					SurveyID:   "survey-2",
					ResponseID: "resp-2",
					SurveyName: "New User Survey",
					CapturedAt: time.Date(2026, 2, 16, 9, 0, 0, 0, time.UTC),
				},
			}, nil
		}
		return []smmodels.SurveyResponseCandidate{}, nil
	}
	listSurveyAgentLinksBySurveyIDsFn = func(surveyIDs []string) (map[string][]smmodels.SurveyAgentLink, error) {
		return map[string][]smmodels.SurveyAgentLink{
			"survey-1": {{SurveyID: "survey-1", AgentID: "agent-1", ButtonLabel: "View Results"}},
			"survey-2": {{SurveyID: "survey-2", AgentID: "agent-2", ButtonLabel: "View Results"}},
		}, nil
	}
	getUserByEmailFn = func(email string) (*models.User, error) {
		return nil, sql.ErrNoRows
	}
	saveUserFn = func(u *models.User) error { return nil }
	generateHashFn = func(length int) (string, error) {
		hashCounter++
		return fmt.Sprintf("hash-%d", hashCounter), nil
	}
	saveEmailHashFn = func(emailHash *models.EmailHash) error {
		savedByEmail[strings.ToLower(strings.TrimSpace(emailHash.Email))]++
		return nil
	}
	generateUnsubscribeTokenFn = func(email string, category string) (string, error) {
		return "unsub-token", nil
	}
	generateMagicLinkFn = func(hash string, appUrlApi string) string {
		return "magic-link"
	}
	generateMagicLinkWithRedirectFn = func(hash string, appUrlApi string, redirectPath string) string {
		return "magic-link-with-sm"
	}
	generateUnsubscribeLinkFn = func(unsubscribeToken string, appUrlApi string) string {
		return "unsubscribe-link"
	}
	getDailyAuthEmailTemplateFn = func(data templates.LoginEmailData) (string, string, error) {
		suffix := ""
		if len(data.MyAgentLinks) > 0 {
			suffix += "-my-agents"
		}
		if len(data.InteractedAgentLinks) > 0 {
			suffix += "-interacted"
		}
		if len(data.RecommendationLinks) > 0 {
			return "daily-html-with-sm" + suffix, "daily-with-sm" + suffix, nil
		}
		return "daily-html-no-sm" + suffix, "daily-no-sm" + suffix, nil
	}
	getNewUserEmailTemplateFn = func(data surveymonkey.NewUserEmailData) (string, string, error) {
		return "new-user-html", "new-user-template", nil
	}
	sendEmailJobWithTemplateFn = func(to string, subject string, textContent string, htmlContent string) {
		sent = append(sent, sentEmail{
			to:      strings.ToLower(strings.TrimSpace(to)),
			subject: subject,
			text:    textContent,
			html:    htmlContent,
		})
	}
	listAgentsFilteredFn = func(userID string, includeStock, includeMarketplace, includeMine, includeUnassigned bool, limit int) ([]models.Agent, error) {
		if userID == "u-sm" {
			return []models.Agent{{ID: "my-agent-1", Name: "My Agent", CreatorID: strPtr("u-sm")}}, nil
		}
		return []models.Agent{}, nil
	}
	getAgentInteractionsForUserFn = func(userID string, excludeIDs []string) ([]models.AgentInteraction, error) {
		if userID == "u-regular" {
			now := time.Now()
			return []models.AgentInteraction{{
				Agent:        models.Agent{ID: "interacted-agent-1", Name: "Chatted Agent"},
				InteractedAt: &now,
			}}, nil
		}
		return []models.AgentInteraction{}, nil
	}

	job := DailyUserEmailJob{}
	if err := job.Execute(); err != nil {
		t.Fatalf("unexpected error on first run: %v", err)
	}
	// Simulate next day run: candidate still not in users, but already in email_hashes.
	// listSurveyResponsesNewCandidatesFn returns empty in this stage.
	if err := job.Execute(); err != nil {
		t.Fatalf("unexpected error on second run: %v", err)
	}

	var newUserEmailSends int
	var smDailySends int
	var regularDailySends int
	for _, email := range sent {
		switch {
		case email.to == newCandidateEmail && email.subject == "Survey Results Analysis" && email.text == "new-user-template":
			newUserEmailSends++
		case email.to == "sm-user@example.com" && strings.Contains(email.subject, "Daily Reminder") && email.text == "daily-with-sm-my-agents":
			smDailySends++
		case email.to == "regular-user@example.com" && strings.Contains(email.subject, "Daily Reminder") && email.text == "daily-no-sm-interacted":
			regularDailySends++
		}
	}

	// (1) New candidates from survey responses get the new-user template.
	if newUserEmailSends != 1 {
		t.Fatalf("expected exactly 1 new-user SurveyMonkey email send, got %d", newUserEmailSends)
	}
	// (2) Candidate is not in users batch but still receives onboarding email from candidates flow.
	if savedByEmail[newCandidateEmail] != 1 {
		t.Fatalf("expected new candidate email hash saved once, got %d", savedByEmail[newCandidateEmail])
	}
	// (3) Candidate not in users and already in email_hashes should not receive another email on next day.
	if newUserEmailSends != 1 {
		t.Fatalf("expected no resend for new candidate on second run")
	}
	// (4) Existing user with SurveyMonkey context gets daily email with SurveyMonkey section + own agent links.
	if smDailySends != 2 {
		t.Fatalf("expected SurveyMonkey-context daily emails (with my-agents) on both runs, got %d", smDailySends)
	}
	// (5) Existing user without SurveyMonkey context gets regular daily email with interacted agent links.
	if regularDailySends != 2 {
		t.Fatalf("expected regular daily emails (with interacted) on both runs, got %d", regularDailySends)
	}
}

func strPtr(s string) *string { return &s }
