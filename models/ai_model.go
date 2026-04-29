package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

type AIModel struct {
	ID                 int             `json:"id"`
	AIProviderID       int             `json:"ai_provider_id"`
	ModelName          string          `json:"model_name"`
	ModelID            string          `json:"model_id"`
	Description        *string         `json:"description,omitempty"`
	ConfigParams       []string        `json:"config_params"`
	OverrideParameters json.RawMessage `json:"override_parameters,omitempty"`
	IsActive           bool            `json:"is_active"`
	IsEnabled          bool            `json:"is_enabled"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type AIModelWithProvider struct {
	AIModel
	ProviderName string `json:"provider_name"`
}

func ListAIModels(providerID *int, providerName *string) ([]AIModelWithProvider, error) {
	var rows *sql.Rows
	var err error
	if providerID != nil {
		rows, err = db.DB.Query(`
			SELECT m.id, m.ai_provider_id, m.model_name, m.model_id, m.description, m.config_params, m.override_parameters,
			       m.is_active, m.is_enabled, m.created_at, m.updated_at,
			       p.provider_name
			FROM ai_models m
			JOIN ai_providers p ON p.id = m.ai_provider_id
			WHERE m.ai_provider_id = $1
			ORDER BY p.provider_name, m.model_name
		`, *providerID)
	} else if providerName != nil && strings.TrimSpace(*providerName) != "" {
		rows, err = db.DB.Query(`
			SELECT m.id, m.ai_provider_id, m.model_name, m.model_id, m.description, m.config_params, m.override_parameters,
			       m.is_active, m.is_enabled, m.created_at, m.updated_at,
			       p.provider_name
			FROM ai_models m
			JOIN ai_providers p ON p.id = m.ai_provider_id
			WHERE p.provider_name = $1
			ORDER BY p.provider_name, m.model_name
		`, *providerName)
	} else {
		rows, err = db.DB.Query(`
			SELECT m.id, m.ai_provider_id, m.model_name, m.model_id, m.description, m.config_params, m.override_parameters,
			       m.is_active, m.is_enabled, m.created_at, m.updated_at,
			       p.provider_name
			FROM ai_models m
			JOIN ai_providers p ON p.id = m.ai_provider_id
			ORDER BY p.provider_name, m.model_name
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []AIModelWithProvider{}
	for rows.Next() {
		var m AIModelWithProvider
		var desc sql.NullString
		var cfg []string
		var overrideParams string
		if err := rows.Scan(&m.ID, &m.AIProviderID, &m.ModelName, &m.ModelID, &desc, pq.Array(&cfg), &overrideParams, &m.IsActive, &m.IsEnabled, &m.CreatedAt, &m.UpdatedAt, &m.ProviderName); err != nil {
			return nil, err
		}
		if desc.Valid {
			d := desc.String
			m.Description = &d
		}
		if cfg == nil {
			m.ConfigParams = []string{}
		} else {
			m.ConfigParams = cfg
		}
		if overrideParams != "" {
			m.OverrideParameters = json.RawMessage(overrideParams)
		}
		list = append(list, m)
	}
	return list, nil
}

func GetAIModelByID(id int) (*AIModelWithProvider, error) {
	row := db.DB.QueryRow(`
		SELECT m.id, m.ai_provider_id, m.model_name, m.model_id, m.description, m.config_params, m.override_parameters,
		       m.is_active, m.is_enabled, m.created_at, m.updated_at,
		       p.provider_name
		FROM ai_models m
		JOIN ai_providers p ON p.id = m.ai_provider_id
		WHERE m.id = $1
	`, id)
	return scanAIModelWithProvider(row)
}

func GetAIModelByModelID(modelID string) (*AIModelWithProvider, error) {
	row := db.DB.QueryRow(`
		SELECT m.id, m.ai_provider_id, m.model_name, m.model_id, m.description, m.config_params, m.override_parameters,
		       m.is_active, m.is_enabled, m.created_at, m.updated_at,
		       p.provider_name
		FROM ai_models m
		JOIN ai_providers p ON p.id = m.ai_provider_id
		WHERE m.model_id = $1
	`, modelID)
	return scanAIModelWithProvider(row)
}

func scanAIModelWithProvider(row *sql.Row) (*AIModelWithProvider, error) {
	var m AIModelWithProvider
	var desc sql.NullString
	var cfg []string
	var overrideParams string
	if err := row.Scan(&m.ID, &m.AIProviderID, &m.ModelName, &m.ModelID, &desc, pq.Array(&cfg), &overrideParams, &m.IsActive, &m.IsEnabled, &m.CreatedAt, &m.UpdatedAt, &m.ProviderName); err != nil {
		return nil, err
	}
	if desc.Valid {
		d := desc.String
		m.Description = &d
	}
	if cfg == nil {
		m.ConfigParams = []string{}
	} else {
		m.ConfigParams = cfg
	}
	if overrideParams != "" {
		m.OverrideParameters = json.RawMessage(overrideParams)
	}
	return &m, nil
}

func itoa(i int) string { return strconv.Itoa(i) }
