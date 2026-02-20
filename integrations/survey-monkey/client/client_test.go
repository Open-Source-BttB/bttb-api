package client

import (
	"database/sql"
	"os"
	"testing"
	"time"

	"bttb/db"
	smmodels "bttb/integrations/survey-monkey/models"
)

func TestListResponses(t *testing.T) {
	db.InitDB()
	cfg, err := smmodels.GetOrganizationConfig("default")
	if err == sql.ErrNoRows {
		t.Skip("no SurveyMonkey organization config found for 'default'")
	}
	if err != nil {
		t.Skipf("failed to load SurveyMonkey organization config: %v", err)
	}
	if !cfg.IsActive {
		t.Skip("SurveyMonkey organization config 'default' is inactive")
	}
	if cfg.AccessToken == "" {
		t.Skip("SurveyMonkey organization config is missing access_token")
	}
	surveyID := os.Getenv("SURVEYMONKEY_SURVEY_ID")
	if surveyID == "" {
		t.Skip("SURVEYMONKEY_SURVEY_ID not set (use a survey ID from sm_surveys_to_agent or SurveyMonkey)")
	}

	since := time.Now().Add(-24 * time.Hour)
	if raw := os.Getenv("SURVEYMONKEY_TEST_START_MODIFIED_AT"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t.Fatalf("invalid SURVEYMONKEY_TEST_START_MODIFIED_AT: %v", err)
		}
		since = parsed
	}

	client, err := NewClient(cfg.AccessToken, cfg.APIBaseURL)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	responses, err := client.ListResponses(t.Context(), surveyID, since)
	if err != nil {
		t.Fatalf("ListResponses failed: %v", err)
	}

	t.Logf("ListResponses returned %d response(s)", len(responses))
}
