package client

import (
	"os"
	"testing"
	"time"
)

func TestListResponses(t *testing.T) {
	token := os.Getenv("SURVEYMONKEY_ACCESS_TOKEN")
	surveyID := os.Getenv("SURVEYMONKEY_SURVEY_ID")
	if token == "" || surveyID == "" {
		t.Skip("SURVEYMONKEY_ACCESS_TOKEN or SURVEYMONKEY_SURVEY_ID not set")
	}

	since := time.Now().Add(-24 * time.Hour)
	if raw := os.Getenv("SURVEYMONKEY_TEST_START_MODIFIED_AT"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t.Fatalf("invalid SURVEYMONKEY_TEST_START_MODIFIED_AT: %v", err)
		}
		since = parsed
	}

	client, err := NewClientFromEnv()
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	responses, err := client.ListResponses(t.Context(), surveyID, since)
	if err != nil {
		t.Fatalf("ListResponses failed: %v", err)
	}

	t.Logf("ListResponses returned %d response(s)", len(responses))
}
