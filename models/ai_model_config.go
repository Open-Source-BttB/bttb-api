package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/lib/pq"
)

type AIModelConfig struct {
	ID         int             `json:"id"`
	AIModelID  int             `json:"ai_model_id"`
	AgentID    *string         `json:"agent_id,omitempty"`
	Name       *string         `json:"name,omitempty"`
	Parameters json.RawMessage `json:"parameters"`
	IsActive   bool            `json:"is_active"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

type AIModelConfigWithModel struct {
	AIModelConfig
	Model AIModelWithProvider `json:"model"`
}

// ResolvedModelParams contains the ai model identity and the effective parameters to use
type ResolvedAiModelConfig struct {
	ID           int             `json:"id"`
	AIModelID    int             `json:"ai_model_id"`
	AgentID      string          `json:"agent_id"`
	ModelID      string          `json:"model_id"`
	ProviderName string          `json:"provider_name"`
	Parameters   json.RawMessage `json:"parameters"`
}

type CreateAIModelConfigInput struct {
	AIModelID  int             `json:"ai_model_id"`
	AgentID    string          `json:"agent_id"`
	Name       *string         `json:"name"`
	Parameters json.RawMessage `json:"parameters"`
	IsActive   *bool           `json:"is_active"`
}

type AIModelConfigUpdate struct {
	AIModelID  int              `json:"ai_model_id"`
	Name       *string          `json:"name"`
	Parameters *json.RawMessage `json:"parameters"`
	IsActive   *bool            `json:"is_active"`
}

func CreateOrUpdateAIModelConfig(in CreateAIModelConfigInput) (*AIModelConfig, error) {
	// Enforce only one active config per agent (agent_id, is_active=true)
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	if isActive {
		if _, err := db.DB.Exec(`UPDATE ai_model_configs SET is_active = FALSE, updated_at = NOW() WHERE agent_id = $1 AND is_active = TRUE`, in.AgentID); err != nil {
			return nil, err
		}
	}
	row := db.DB.QueryRow(`
		INSERT INTO ai_model_configs (ai_model_id, agent_id, name, parameters, is_active)
		VALUES ($1, $2, $3, COALESCE($4::jsonb, '{}'::jsonb), $5)
		RETURNING id, ai_model_id, agent_id, name, parameters, is_active, created_at, updated_at
    `, in.AIModelID, in.AgentID, in.Name, nullIfEmptyJSON(in.Parameters), isActive)
	var out AIModelConfig
	var agent sql.NullString
	var name sql.NullString
	var params string
	if err := row.Scan(&out.ID, &out.AIModelID, &agent, &name, &params, &out.IsActive, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	if agent.Valid {
		v := agent.String
		out.AgentID = &v
	}
	if name.Valid {
		v := name.String
		out.Name = &v
	}
	if params != "" {
		out.Parameters = json.RawMessage(params)
	}
	return &out, nil
}

func GetPlatformDefaultConfig() (*AIModelConfigWithModel, error) {
	row := db.DB.QueryRow(`
		SELECT c.id, c.ai_model_id, c.agent_id, c.name, c.parameters, c.is_active, c.created_at, c.updated_at,
		       m.id, m.ai_provider_id, m.model_name, m.model_id, m.description, m.config_params, m.override_parameters, m.is_active, m.is_enabled, m.created_at, m.updated_at,
		       p.provider_name
		FROM ai_model_configs c
		JOIN ai_models m ON m.id = c.ai_model_id
		JOIN ai_providers p ON p.id = m.ai_provider_id
		WHERE c.agent_id IS NULL
		ORDER BY c.created_at DESC
		LIMIT 1
	`)
	return scanAIModelConfigWithModel(row)
}

// GetActiveConfigForAgent returns the active ai_model_config for a given agent
// (agent-specific) along with its associated model details. If multiple exist,
// the most recently created one is returned.
func GetActiveConfigForAgent(agentID string) (*AIModelConfigWithModel, error) {
	row := db.DB.QueryRow(`
        SELECT c.id, c.ai_model_id, c.agent_id, c.name, c.parameters, c.is_active, c.created_at, c.updated_at,
               m.id, m.ai_provider_id, m.model_name, m.model_id, m.description, m.config_params, m.override_parameters, m.is_active, m.is_enabled, m.created_at, m.updated_at,
               p.provider_name
        FROM ai_model_configs c
        JOIN ai_models m ON m.id = c.ai_model_id
        JOIN ai_providers p ON p.id = m.ai_provider_id
        WHERE c.agent_id = $1 AND c.is_active = TRUE
        ORDER BY c.created_at DESC
        LIMIT 1
    `, agentID)
	return scanAIModelConfigWithModel(row)
}

// ResolveModelParamsForAgent returns the effective model (model_id) and parameters to use
// for the given agent, falling back to the platform default configuration when the agent
// does not have an active configuration.
func ResolveModelParamsForAgent(agentID string) (*ResolvedAiModelConfig, error) {
	// Try agent-scoped active configuration first
	var out ResolvedAiModelConfig
	var params string
	err := db.DB.QueryRow(`
        SELECT c.id, m.id, c.agent_id, m.model_id, p.provider_name, COALESCE(c.parameters, '{}'::jsonb)::text
        FROM ai_model_configs c
        JOIN ai_models m ON m.id = c.ai_model_id
        JOIN ai_providers p ON p.id = m.ai_provider_id
        WHERE c.agent_id = $1 AND c.is_active = TRUE
        ORDER BY c.created_at DESC
        LIMIT 1
    `, agentID).Scan(&out.ID, &out.AIModelID, &out.AgentID, &out.ModelID, &out.ProviderName, &params)
	if err == nil {
		out.Parameters = json.RawMessage(params)
		return &out, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	// Fallback to platform default (agent_id IS NULL)
	var agentIDNull sql.NullString
	err = db.DB.QueryRow(`
        SELECT c.id, m.id, c.agent_id, m.model_id, p.provider_name, COALESCE(c.parameters, '{}'::jsonb)::text
        FROM ai_model_configs c
        JOIN ai_models m ON m.id = c.ai_model_id
        JOIN ai_providers p ON p.id = m.ai_provider_id
        WHERE c.agent_id IS NULL AND c.is_active = TRUE
        ORDER BY c.created_at DESC
        LIMIT 1
    `).Scan(&out.ID, &out.AIModelID, &agentIDNull, &out.ModelID, &out.ProviderName, &params)
	if err != nil {
		return nil, err
	}
	if agentIDNull.Valid {
		out.AgentID = agentIDNull.String
	} else {
		out.AgentID = ""
	}
	out.Parameters = json.RawMessage(params)
	return &out, nil
}

func GetAIModelConfigByID(id int) (*AIModelConfig, error) {
	row := db.DB.QueryRow(`
        SELECT id, ai_model_id, agent_id, name, parameters, is_active, created_at, updated_at
        FROM ai_model_configs
        WHERE id = $1
    `, id)
	var out AIModelConfig
	var agent sql.NullString
	var name sql.NullString
	var params string
	if err := row.Scan(&out.ID, &out.AIModelID, &agent, &name, &params, &out.IsActive, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	if agent.Valid {
		v := agent.String
		out.AgentID = &v
	}
	if name.Valid {
		v := name.String
		out.Name = &v
	}
	if params != "" {
		out.Parameters = json.RawMessage(params)
	}
	return &out, nil
}

// UpdateAIModelConfig updates fields; if setting is_active=true, it deactivates any other active config for the same agent.
func UpdateAIModelConfig(id int, update AIModelConfigUpdate) (*AIModelConfig, error) {
	// Fetch agent_id for this config
	var agent sql.NullString
	if err := db.DB.QueryRow(`SELECT agent_id FROM ai_model_configs WHERE id = $1`, id).Scan(&agent); err != nil {
		return nil, err
	}
	if update.IsActive != nil && *update.IsActive && agent.Valid {
		if _, err := db.DB.Exec(`UPDATE ai_model_configs SET is_active = FALSE, updated_at = NOW() WHERE agent_id = $1 AND is_active = TRUE AND id <> $2`, agent.String, id); err != nil {
			return nil, err
		}
	}

	// Build update
	setParts := []string{}
	args := []any{}
	idx := 1
	if update.AIModelID != 0 {
		setParts = append(setParts, "ai_model_id = $"+itoa(idx))
		args = append(args, update.AIModelID)
		idx++
	}
	if update.Name != nil {
		setParts = append(setParts, "name = $"+itoa(idx))
		args = append(args, *update.Name)
		idx++
	}
	if update.Parameters != nil {
		// Fetch allowed config params for the AI model for this config
		var aiModelID int
		if err := db.DB.QueryRow(`SELECT ai_model_id FROM ai_model_configs WHERE id = $1`, id).Scan(&aiModelID); err != nil {
			return nil, err
		}

		allowedParams := []string{}
		if err := db.DB.QueryRow(`SELECT config_params FROM ai_models WHERE id = $1`, aiModelID).Scan(pq.Array(&allowedParams)); err != nil {
			return nil, err
		}

		// Filter input parameters: only keep allowed ones
		var incoming map[string]interface{}
		clean := map[string]interface{}{}
		if err := json.Unmarshal(*update.Parameters, &incoming); err == nil {
			allowedSet := make(map[string]struct{}, len(allowedParams))
			for _, p := range allowedParams {
				allowedSet[p] = struct{}{}
			}
			for k, v := range incoming {
				if _, ok := allowedSet[k]; ok {
					clean[k] = v
				}
			}
		}
		filteredBytes, _ := json.Marshal(clean)
		setParts = append(setParts, "parameters = COALESCE($"+itoa(idx)+"::jsonb, '{}'::jsonb)")
		args = append(args, nullIfEmptyJSON(json.RawMessage(filteredBytes)))
		idx++
	}
	if update.IsActive != nil {
		setParts = append(setParts, "is_active = $"+itoa(idx))
		args = append(args, *update.IsActive)
		idx++
	}
	if len(setParts) > 0 {
		args = append(args, id)
		query := "UPDATE ai_model_configs SET " + strings.Join(setParts, ", ") + ", updated_at = NOW() WHERE id = $" + itoa(idx)
		if _, err := db.DB.Exec(query, args...); err != nil {
			return nil, err
		}
	}
	return GetAIModelConfigByID(id)
}

func GetAgentModelConfig(agentID string, aiModelID int) (*AIModelConfig, error) {
	row := db.DB.QueryRow(`
		SELECT id, ai_model_id, agent_id, name, parameters, is_active, created_at, updated_at
		FROM ai_model_configs
		WHERE agent_id = $1 AND ai_model_id = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, agentID, aiModelID)
	var out AIModelConfig
	var agent sql.NullString
	var name sql.NullString
	var params string
	if err := row.Scan(&out.ID, &out.AIModelID, &agent, &name, &params, &out.IsActive, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	if agent.Valid {
		v := agent.String
		out.AgentID = &v
	}
	if name.Valid {
		v := name.String
		out.Name = &v
	}
	if params != "" {
		out.Parameters = json.RawMessage(params)
	}
	return &out, nil
}

func scanAIModelConfigWithModel(row *sql.Row) (*AIModelConfigWithModel, error) {
	var c AIModelConfigWithModel
	var agent sql.NullString
	var name sql.NullString
	var params string
	var desc sql.NullString
	var cfg []string
	var overrideParams string
	if err := row.Scan(
		&c.ID, &c.AIModelID, &agent, &name, &params, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
		&c.Model.ID, &c.Model.AIProviderID, &c.Model.ModelName, &c.Model.ModelID, &desc, pq.Array(&cfg), &overrideParams, &c.Model.IsActive, &c.Model.IsEnabled, &c.Model.CreatedAt, &c.Model.UpdatedAt,
		&c.Model.ProviderName,
	); err != nil {
		return nil, err
	}
	if agent.Valid {
		v := agent.String
		c.AgentID = &v
	}
	if name.Valid {
		v := name.String
		c.Name = &v
	}
	if params != "" {
		c.Parameters = json.RawMessage(params)
	}
	if desc.Valid {
		d := desc.String
		c.Model.Description = &d
	}
	if cfg == nil {
		c.Model.ConfigParams = []string{}
	} else {
		c.Model.ConfigParams = cfg
	}
	if overrideParams != "" {
		c.Model.OverrideParameters = json.RawMessage(overrideParams)
	}
	return &c, nil
}
