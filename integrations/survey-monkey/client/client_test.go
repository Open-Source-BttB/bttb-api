package client

import (
	"os"
	"testing"
	"time"

	"bttb/db"
)

func TestListResponses(t *testing.T) {
	db.InitDB()
	accessToken := os.Getenv("SURVEYMONKEY_ACCESS_TOKEN")
	if accessToken == "" {
		t.Skip("SURVEYMONKEY_ACCESS_TOKEN not set")
	}
	apiBaseURL := os.Getenv("SURVEYMONKEY_API_BASE_URL")
	surveyID := os.Getenv("SURVEYMONKEY_SURVEY_ID")
	if surveyID == "" {
		t.Skip("SURVEYMONKEY_SURVEY_ID not set")
	}

	since := time.Now().Add(-24 * time.Hour)
	if raw := os.Getenv("SURVEYMONKEY_TEST_START_MODIFIED_AT"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t.Fatalf("invalid SURVEYMONKEY_TEST_START_MODIFIED_AT: %v", err)
		}
		since = parsed
	}

	client, err := NewClient(accessToken, apiBaseURL)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	responses, err := client.ListResponses(t.Context(), surveyID, since)
	if err != nil {
		t.Fatalf("ListResponses failed: %v", err)
	}

	t.Logf("ListResponses returned %d response(s)", len(responses))
}
