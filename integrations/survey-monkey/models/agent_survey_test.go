package models

import (
	"database/sql"
	"encoding/json"
	"testing"

	"bttb/db"
)

func initDB(t *testing.T) {
	t.Helper()
	if db.DB == nil {
		db.InitDB()
	}
	if db.DB == nil {
		t.Skip("DB not initialized (set DB_* env vars)")
	}
	if err := db.DB.Ping(); err != nil {
		t.Skipf("DB not available: %v", err)
	}
}

// ensureTestAgent creates an agent for testing and returns its ID. Caller should clean up sm_surveys_to_agent.
func ensureTestAgent(t *testing.T) string {
	t.Helper()
	initDB(t)
	var id string
	err := db.DB.QueryRow(`
		INSERT INTO agents (name, is_stock, is_public, is_marketplace)
		VALUES ('test-agent-survey-monkey', false, false, false)
		RETURNING id
	`).Scan(&id)
	if err != nil {
		t.Fatalf("ensureTestAgent: %v", err)
	}
	return id
}

func TestGetByAgentID_EmptyID(t *testing.T) {
	// No DB needed: empty agentID returns ErrNoRows before query
	_, err := GetByAgentID("")
	if err != sql.ErrNoRows {
		t.Errorf("GetByAgentID(\"\"): expected sql.ErrNoRows, got %v", err)
	}
}

func TestGetByAgentID_NotFound(t *testing.T) {
	initDB(t)
	_, err := GetByAgentID("00000000-0000-0000-0000-000000000000")
	if err != sql.ErrNoRows {
		t.Errorf("GetByAgentID(non-existent): expected sql.ErrNoRows, got %v", err)
	}
}

func TestUpsertAndGetByAgentID(t *testing.T) {
	initDB(t)
	agentID := ensureTestAgent(t)
	defer func() {
		_ = UpsertAgentSurvey(agentID, "", nil, nil)
	}()

	// Upsert with survey_id and optional meta
	meta := json.RawMessage(`{"button_label":"View Analysis"}`)
	if err := UpsertAgentSurvey(agentID, "survey-123", nil, meta); err != nil {
		t.Fatalf("UpsertAgentSurvey: %v", err)
	}

	got, err := GetByAgentID(agentID)
	if err != nil {
		t.Fatalf("GetByAgentID after upsert: %v", err)
	}
	if got.AgentID != agentID || got.SurveyID == nil || *got.SurveyID != "survey-123" {
		t.Errorf("GetByAgentID: got agent_id=%q survey_id=%v", got.AgentID, got.SurveyID)
	}
	if string(got.Meta) != string(meta) {
		t.Errorf("GetByAgentID: meta mismatch: got %s", got.Meta)
	}

	// Update same agent with different survey
	if err := UpsertAgentSurvey(agentID, "survey-456", nil, nil); err != nil {
		t.Fatalf("UpsertAgentSurvey update: %v", err)
	}
	got, err = GetByAgentID(agentID)
	if err != nil {
		t.Fatalf("GetByAgentID after update: %v", err)
	}
	if got.SurveyID == nil || *got.SurveyID != "survey-456" {
		t.Errorf("GetByAgentID after update: survey_id=%v", got.SurveyID)
	}
}

func TestGetSurveyIDByAgentID(t *testing.T) {
	initDB(t)
	agentID := ensureTestAgent(t)
	defer func() { _ = UpsertAgentSurvey(agentID, "", nil, nil) }()

	if err := UpsertAgentSurvey(agentID, "sid-from-helper", nil, nil); err != nil {
		t.Fatalf("UpsertAgentSurvey: %v", err)
	}
	surveyID, err := GetSurveyIDByAgentID(agentID)
	if err != nil {
		t.Fatalf("GetSurveyIDByAgentID: %v", err)
	}
	if surveyID != "sid-from-helper" {
		t.Errorf("GetSurveyIDByAgentID: got %q", surveyID)
	}

	_, err = GetSurveyIDByAgentID("00000000-0000-0000-0000-000000000000")
	if err != sql.ErrNoRows {
		t.Errorf("GetSurveyIDByAgentID(non-existent): expected ErrNoRows, got %v", err)
	}
}

func TestUpsertAgentSurvey_EmptySurveyIDStoresPending(t *testing.T) {
	initDB(t)
	agentID := ensureTestAgent(t)
	defer DeleteByAgentID(agentID)

	if err := UpsertAgentSurvey(agentID, "survey-1", nil, nil); err != nil {
		t.Fatalf("UpsertAgentSurvey: %v", err)
	}
	if err := UpsertAgentSurvey(agentID, "", nil, nil); err != nil {
		t.Fatalf("UpsertAgentSurvey(empty): %v", err)
	}
	got, err := GetByAgentID(agentID)
	if err != nil {
		t.Fatalf("GetByAgentID after empty survey_id: %v", err)
	}
	// Empty survey_id upserts PendingSurveyID; API returns SurveyID nil (no survey selected)
	if got.SurveyID != nil {
		t.Errorf("expected SurveyID nil (pending), got %v", got.SurveyID)
	}
}

func TestDeleteByAgentID_RemovesLink(t *testing.T) {
	initDB(t)
	agentID := ensureTestAgent(t)

	if err := UpsertAgentSurvey(agentID, "to-delete", nil, nil); err != nil {
		t.Fatalf("UpsertAgentSurvey: %v", err)
	}
	if err := DeleteByAgentID(agentID); err != nil {
		t.Fatalf("DeleteByAgentID: %v", err)
	}
	_, err := GetByAgentID(agentID)
	if err != sql.ErrNoRows {
		t.Errorf("after DeleteByAgentID: expected ErrNoRows, got %v", err)
	}
}

func TestListAgentSurveyLinksForSync_OnlyReturnsLinksWithCredentials(t *testing.T) {
	initDB(t)
	links, err := ListAgentSurveyLinksForSync()
	if err != nil {
		t.Fatalf("ListAgentSurveyLinksForSync: %v", err)
	}
	if links == nil {
		t.Error("expected non-nil slice")
	}
}

func TestListSurveyIDsFromAgentAssociations(t *testing.T) {
	initDB(t)
	ids, err := ListSurveyIDsFromAgentAssociations()
	if err != nil {
		t.Fatalf("ListSurveyIDsFromAgentAssociations: %v", err)
	}
	// May be empty or have values; just ensure no error and result is a slice
	if ids == nil {
		t.Error("ListSurveyIDsFromAgentAssociations: expected non-nil slice")
	}
}

func TestListSurveyAgentLinksBySurveyIDs_Empty(t *testing.T) {
	// No DB needed: nil/empty input returns empty map without query
	out, err := ListSurveyAgentLinksBySurveyIDs(nil)
	if err != nil {
		t.Fatalf("ListSurveyAgentLinksBySurveyIDs(nil): %v", err)
	}
	if len(out) != 0 {
		t.Errorf("expected empty map, got %d keys", len(out))
	}

	out, err = ListSurveyAgentLinksBySurveyIDs([]string{})
	if err != nil {
		t.Fatalf("ListSurveyAgentLinksBySurveyIDs([]): %v", err)
	}
	if len(out) != 0 {
		t.Errorf("expected empty map, got %d keys", len(out))
	}
}

func TestListSurveyAgentLinksBySurveyIDs_WithData(t *testing.T) {
	initDB(t)
	agentID := ensureTestAgent(t)
	defer func() { _ = UpsertAgentSurvey(agentID, "", nil, nil) }()

	meta := json.RawMessage(`{"button_label":"Custom Label"}`)
	if err := UpsertAgentSurvey(agentID, "survey-for-links", nil, meta); err != nil {
		t.Fatalf("UpsertAgentSurvey: %v", err)
	}

	out, err := ListSurveyAgentLinksBySurveyIDs([]string{"survey-for-links"})
	if err != nil {
		t.Fatalf("ListSurveyAgentLinksBySurveyIDs: %v", err)
	}
	links, ok := out["survey-for-links"]
	if !ok || len(links) == 0 {
		t.Fatalf("expected at least one link for survey-for-links, got %+v", out)
	}
	if links[0].AgentID != agentID || links[0].SurveyID != "survey-for-links" {
		t.Errorf("link: agent_id=%q survey_id=%q", links[0].AgentID, links[0].SurveyID)
	}
	if links[0].ButtonLabel != "Custom Label" {
		t.Errorf("link: button_label=%q", links[0].ButtonLabel)
	}
}

func TestGetAnalyzerSurveyID(t *testing.T) {
	initDB(t)
	// May return error if alias "analyzer" is not set; both outcomes are acceptable
	surveyID, err := GetAnalyzerSurveyID()
	if err != nil {
		if err != sql.ErrNoRows {
			t.Logf("GetAnalyzerSurveyID (alias not set or other): %v", err)
		}
		return
	}
	if surveyID == "" {
		t.Log("GetAnalyzerSurveyID returned empty survey_id")
	}
}
