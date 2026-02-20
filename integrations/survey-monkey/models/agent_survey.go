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

// AgentSurvey is the full row from sm_surveys_to_agent (agent_id, survey_id, org_config_id, meta).
// Meta is a flexible JSON object (e.g. button_label for email "View Results" replacement, and future settings).
// SurveyID is nil when empty so the UI receives "survey_id": null.
type AgentSurvey struct {
	AgentID     string          `json:"agent_id"`
	SurveyID    *string         `json:"survey_id"`
	OrgConfigID *int64          `json:"org_config_id,omitempty"`
	Meta        json.RawMessage `json:"meta,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type SurveyAgentLink struct {
	SurveyID    string `json:"survey_id"`
	AgentID     string `json:"agent_id"`
	ButtonLabel string `json:"button_label,omitempty"`
}

// GetByAgentID returns the Survey Monkey config for the agent, or sql.ErrNoRows if none.
func GetByAgentID(agentID string) (*AgentSurvey, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil, sql.ErrNoRows
	}
	row := db.DB.QueryRow(`
		SELECT agent_id, survey_id, org_config_id, meta, created_at, updated_at
		FROM sm_surveys_to_agent
		WHERE agent_id = $1
		LIMIT 1
	`, agentID)
	var r AgentSurvey
	var surveyID string
	var orgConfigID sql.NullInt64
	var meta sql.NullString
	if err := row.Scan(&r.AgentID, &surveyID, &orgConfigID, &meta, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	if strings.TrimSpace(surveyID) != "" {
		r.SurveyID = &surveyID
	}
	if orgConfigID.Valid {
		r.OrgConfigID = &orgConfigID.Int64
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

// UpsertAgentSurvey creates or updates the agent's Survey Monkey link (survey_id, org_config_id, meta).
func UpsertAgentSurvey(agentID string, surveyID string, orgConfigID *int64, meta json.RawMessage) error {
	agentID = strings.TrimSpace(agentID)
	surveyID = strings.TrimSpace(surveyID)
	if surveyID == "" {
		return DeleteByAgentID(agentID)
	}
	var orgID interface{}
	if orgConfigID != nil {
		orgID = *orgConfigID
	} else {
		orgID = nil
	}
	var metaVal interface{}
	if len(meta) > 0 {
		metaVal = meta
	} else {
		metaVal = nil
	}
	_, err := db.DB.Exec(`
		INSERT INTO sm_surveys_to_agent (agent_id, survey_id, org_config_id, meta)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (agent_id)
		DO UPDATE SET
			survey_id = EXCLUDED.survey_id,
			org_config_id = EXCLUDED.org_config_id,
			meta = EXCLUDED.meta,
			updated_at = NOW()
	`, agentID, surveyID, orgID, metaVal)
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

// ListSurveyIDsFromAgentAssociations returns all distinct survey_id values from sm_surveys_to_agent.
func ListSurveyIDsFromAgentAssociations() ([]string, error) {
	rows, err := db.DB.Query(`
		SELECT DISTINCT survey_id FROM sm_surveys_to_agent WHERE survey_id != ''
	`)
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
