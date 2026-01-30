package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/lib/pq"
)

const platformDefaultModelID = "gpt-4.1"

type providerSeed struct {
	ProviderName string          `json:"provider_name"`
	Parameters   json.RawMessage `json:"parameters"`
}

type modelSeed struct {
	ModelName    string          `json:"model_name"`
	ModelID      string          `json:"model_id"`
	Description  string          `json:"description"`
	ConfigParams []string        `json:"config_params"`
	Parameters   json.RawMessage `json:"parameters"`
	OverrideParameters json.RawMessage `json:"override_parameters"`
	IsActive     *bool           `json:"is_active"`
	IsEnabled    *bool           `json:"is_enabled"`
}

func seedAIs(tx *sql.Tx) error {
	root := "db/seed/ai_models"
	// Ensure one platform default (agent_id NULL) overall
	if _, err := tx.Exec(`DELETE FROM ai_model_configs WHERE agent_id IS NULL`); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		providerDir := filepath.Join(root, e.Name())

		// provider.json
		provPath := filepath.Join(providerDir, "provider.json")
		provBytes, err := os.ReadFile(provPath)
		if err != nil {
			return err
		}
		var prov providerSeed
		if err := json.Unmarshal(provBytes, &prov); err != nil {
			return err
		}
		if strings.TrimSpace(prov.ProviderName) == "" {
			return errors.New("provider_name missing in " + provPath)
		}

		// upsert provider
		var providerID int
		if err := tx.QueryRow(`
            INSERT INTO ai_providers (provider_name, parameters)
            VALUES ($1, COALESCE($2::jsonb, '{}'::jsonb))
            ON CONFLICT (provider_name) DO UPDATE
                SET parameters = EXCLUDED.parameters,
                    updated_at = NOW()
            RETURNING id
        `, prov.ProviderName, nullIfEmptyJSON(prov.Parameters)).Scan(&providerID); err != nil {
			return err
		}

		// extract provider parameter names for config_params
		paramNames := extractParamNames(prov.Parameters)

		// models.json (array)
		modelsPath := filepath.Join(providerDir, "models.json")
		if b, err := os.ReadFile(modelsPath); err == nil {
			if err := upsertModels(tx, providerID, b, paramNames); err != nil {
				return err
			}
		}

		// any additional *.json model files (exclude provider.json and models.json)
		modelFiles, _ := os.ReadDir(providerDir)
		for _, mf := range modelFiles {
			if mf.IsDir() {
				continue
			}
			name := mf.Name()
			if !strings.HasSuffix(strings.ToLower(name), ".json") {
				continue
			}
			if name == "provider.json" || name == "models.json" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(providerDir, name))
			if err != nil {
				return err
			}
			if err := upsertModels(tx, providerID, b, paramNames); err != nil {
				return err
			}
		}
	}

	return nil
}

func upsertModels(tx *sql.Tx, providerID int, data []byte, paramNames []string) error {
	// supports either an array of models or a single model object
	var arr []modelSeed
	if len(data) == 0 || strings.TrimSpace(string(data)) == "" {
		return nil
	}

	if strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
		if err := json.Unmarshal(data, &arr); err != nil {
			return err
		}
		for _, m := range arr {
			if err := upsertModel(tx, providerID, &m, paramNames); err != nil {
				return err
			}
		}
		return nil
	}

	var one modelSeed
	if err := json.Unmarshal(data, &one); err != nil {
		return err
	}
	return upsertModel(tx, providerID, &one, paramNames)
}

func upsertModel(tx *sql.Tx, providerID int, m *modelSeed, paramNames []string) error {
	if strings.TrimSpace(m.ModelID) == "" || strings.TrimSpace(m.ModelName) == "" {
		return nil
	}
	// defaults
	isActive := true
	if m.IsActive != nil {
		isActive = *m.IsActive
	}
	isEnabled := true
	if m.IsEnabled != nil {
		isEnabled = *m.IsEnabled
	}

	// Determine config_params for this model:
	// prefer model-specific config_params when provided; otherwise fallback to provider-wide names
	effectiveConfigParams := m.ConfigParams
	if len(effectiveConfigParams) == 0 {
		effectiveConfigParams = paramNames
	}

	var modelID int
	if err := tx.QueryRow(`
        INSERT INTO ai_models (ai_provider_id, model_name, model_id, description, is_active, is_enabled, config_params, override_parameters)
        VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE($8::jsonb, '{}'::jsonb))
        ON CONFLICT (model_id) DO UPDATE
            SET model_name = EXCLUDED.model_name,
                description = EXCLUDED.description,
                is_active = EXCLUDED.is_active,
                is_enabled = EXCLUDED.is_enabled,
                config_params = EXCLUDED.config_params,
                override_parameters = EXCLUDED.override_parameters,
                updated_at = NOW()
        RETURNING id
    `, providerID, m.ModelName, m.ModelID, m.Description, isActive, isEnabled, pq.Array(effectiveConfigParams), nullIfEmptyJSON(m.OverrideParameters)).Scan(&modelID); err != nil {
		return err
	}

	// Insert platform default only for the single platform default model ID
	if strings.EqualFold(platformDefaultModelID, m.ModelID) {
		_, err := tx.Exec(`
            INSERT INTO ai_model_configs (ai_model_id, agent_id, name, parameters, is_active)
            VALUES ($1, NULL, $2, COALESCE($3::jsonb, '{}'::jsonb), TRUE)
        `, modelID, m.ModelName, nullIfEmptyJSON(m.Parameters))
		return err
	}
	return nil
}

// local helper to normalize optional JSON fields into nullable database values
func nullIfEmptyJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" || s == "[]" || s == "{}" || s == "\"\"" {
		return nil
	}
	return s
}

func extractParamNames(raw json.RawMessage) []string {
	names := []string{}
	if len(raw) == 0 {
		return names
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return names
	}
	for k := range obj {
		k = strings.TrimSpace(k)
		if k != "" {
			names = append(names, k)
		}
	}
	return names
}
