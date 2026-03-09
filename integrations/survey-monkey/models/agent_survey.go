package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	coremodels "bttb/models"
	"github.com/lib/pq"
)

// PendingSurveyID is stored in survey_id when only credentials are saved (no survey selected yet).
// Sync and listing skip rows with this value.
const PendingSurveyID = "__pending__"

// SurveyMetaItem is a single survey entry in meta.surveys (id, title for dropdown).
type SurveyMetaItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// AgentSurvey is the full row from sm_surveys_to_agent (agent_id, survey_id, credential_id, meta).
// Meta is a flexible JSON object for UI settings (button_label, note).
// SurveyID is nil when empty so the UI receives "survey_id": null; PendingSurveyID is treated as "no survey selected".
type AgentSurvey struct {
	AgentID      string          `json:"agent_id"`
	SurveyID     *string         `json:"survey_id"`
	CredentialID *int64          `json:"credential_id,omitempty"`
	Meta         json.RawMessage `json:"meta,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type SurveyAgentLink struct {
	SurveyID    string `json:"survey_id"`
	AgentID     string `json:"agent_id"`
	ButtonLabel string `json:"button_label,omitempty"`
}

// AgentSurveyLinkForSync is one row used by the sync job (per-agent credentials).
type AgentSurveyLinkForSync struct {
	AgentID     string
	SurveyID    string
	AccessToken string
	APIBaseURL  string
}

// GetByAgentID returns the Survey Monkey config for the agent, or sql.ErrNoRows if none.
func GetByAgentID(agentID string) (*AgentSurvey, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil, sql.ErrNoRows
	}
	row := db.DB.QueryRow(`
		SELECT agent_id, survey_id, credential_id, meta, created_at, updated_at
		FROM sm_surveys_to_agent
		WHERE agent_id = $1
		LIMIT 1
	`, agentID)
	var r AgentSurvey
	var surveyID sql.NullString
	var credentialID sql.NullInt64
	var meta sql.NullString
	if err := row.Scan(&r.AgentID, &surveyID, &credentialID, &meta, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	if surveyID.Valid {
		s := strings.TrimSpace(surveyID.String)
		if s != "" && s != PendingSurveyID {
			r.SurveyID = &s
		}
	}
	if credentialID.Valid {
		r.CredentialID = &credentialID.Int64
	}
	if meta.Valid && meta.String != "" {
		r.Meta = json.RawMessage(meta.String)
	}
	return &r, nil
}

// DeleteByAgentID removes the agent's Survey Monkey association from sm_surveys_to_agent.
func DeleteByAgentID(agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil
	}
	_, err := db.DB.Exec(`DELETE FROM sm_surveys_to_agent WHERE agent_id = $1`, agentID)
	return err
}

// UpsertAgentSurvey creates or updates the agent's Survey Monkey link (survey_id, credential_id, meta).
// Pass empty surveyID when no survey is selected yet; it is stored as NULL in the DB.
func UpsertAgentSurvey(agentID string, surveyID string, credentialID *int64, meta json.RawMessage) error {
	agentID = strings.TrimSpace(agentID)
	surveyID = strings.TrimSpace(surveyID)
	var surveyIDVal interface{}
	if surveyID != "" {
		surveyIDVal = surveyID
	} else {
		surveyIDVal = nil
	}
	var credID interface{}
	if credentialID != nil {
		credID = *credentialID
	} else {
		credID = nil
	}
	var metaVal interface{}
	if len(meta) > 0 {
		metaVal = meta
	} else {
		metaVal = nil
	}
	_, err := db.DB.Exec(`
		INSERT INTO sm_surveys_to_agent (agent_id, survey_id, credential_id, meta)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (agent_id)
		DO UPDATE SET
			survey_id = EXCLUDED.survey_id,
			credential_id = EXCLUDED.credential_id,
			meta = EXCLUDED.meta,
			updated_at = NOW()
	`, agentID, surveyIDVal, credID, metaVal)
	return err
}

// GetSurveyIDByAgentID returns the Survey Monkey survey_id linked to the agent, or sql.ErrNoRows if none.
func GetSurveyIDByAgentID(agentID string) (string, error) {
	r, err := GetByAgentID(agentID)
	if err != nil {
		return "", err
	}
	if r.SurveyID == nil {
		return "", nil
	}
	return *r.SurveyID, nil
}

// ListAgentSurveyLinksForSync returns one entry per agent link that has credential_id and a real survey_id (excludes PendingSurveyID).
// Used by the sync job to run per-agent-link with credentials from sm_credentials.
func ListAgentSurveyLinksForSync() ([]AgentSurveyLinkForSync, error) {
	rows, err := db.DB.Query(`
		SELECT a.agent_id, a.survey_id, c.access_token, c.api_base_url
		FROM sm_surveys_to_agent a
		INNER JOIN sm_credentials c ON c.id = a.credential_id
		WHERE a.survey_id IS NOT NULL
		  AND a.survey_id != ''
		  AND a.survey_id != $1
		  AND a.credential_id IS NOT NULL
		  AND c.is_active = TRUE
	`, PendingSurveyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentSurveyLinkForSync
	for rows.Next() {
		var item AgentSurveyLinkForSync
		if err := rows.Scan(&item.AgentID, &item.SurveyID, &item.AccessToken, &item.APIBaseURL); err != nil {
			return nil, err
		}
		item.SurveyID = strings.TrimSpace(item.SurveyID)
		item.AccessToken = strings.TrimSpace(item.AccessToken)
		item.APIBaseURL = strings.TrimSpace(item.APIBaseURL)
		if item.SurveyID == "" || item.AccessToken == "" {
			continue
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListSurveyIDsFromAgentAssociations returns all distinct survey_id values from sm_surveys_to_agent (excludes PendingSurveyID).
func ListSurveyIDsFromAgentAssociations() ([]string, error) {
	rows, err := db.DB.Query(`
		SELECT DISTINCT survey_id FROM sm_surveys_to_agent WHERE survey_id IS NOT NULL AND survey_id != '' AND survey_id != $1
	`, PendingSurveyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListSurveyAgentLinksBySurveyIDs returns agent links for each survey_id.
// button_label is read from meta.button_label when present.
func ListSurveyAgentLinksBySurveyIDs(surveyIDs []string) (map[string][]SurveyAgentLink, error) {
	normalized := make([]string, 0, len(surveyIDs))
	for _, surveyID := range surveyIDs {
		surveyID = strings.TrimSpace(surveyID)
		if surveyID != "" {
			normalized = append(normalized, surveyID)
		}
	}
	if len(normalized) == 0 {
		return map[string][]SurveyAgentLink{}, nil
	}

	rows, err := db.DB.Query(`
		SELECT survey_id, agent_id, meta
		FROM sm_surveys_to_agent
		WHERE survey_id = ANY($1)
	`, pq.Array(normalized))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]SurveyAgentLink)
	for rows.Next() {
		var link SurveyAgentLink
		var meta sql.NullString
		if err := rows.Scan(&link.SurveyID, &link.AgentID, &meta); err != nil {
			return nil, err
		}
		if meta.Valid && strings.TrimSpace(meta.String) != "" {
			var parsed map[string]interface{}
			if err := json.Unmarshal([]byte(meta.String), &parsed); err == nil {
				if raw, ok := parsed["button_label"]; ok {
					if label, ok := raw.(string); ok {
						link.ButtonLabel = strings.TrimSpace(label)
					}
				}
			}
		}
		out[link.SurveyID] = append(out[link.SurveyID], link)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetAnalyzerSurveyID returns the survey_id linked to the agent with alias "analyzer", or empty if none.
func GetAnalyzerSurveyID() (string, error) {
	agentID, err := coremodels.ResolveAlias("agent", "analyzer")
	if err == sql.ErrNoRows || err != nil {
		return "", err
	}
	return GetSurveyIDByAgentID(agentID)
}
