package models

import (
	"bttb/db"
	"encoding/json"
	"time"
)

type AIProvider struct {
	ID           int             `json:"id"`
	ProviderName string          `json:"provider_name"`
	Parameters   json.RawMessage `json:"parameters"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

func ListAIProviders() ([]AIProvider, error) {
	rows, err := db.DB.Query(`
		SELECT id, provider_name, parameters, created_at, updated_at
		FROM ai_providers
		ORDER BY provider_name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []AIProvider{}
	for rows.Next() {
		var p AIProvider
		var params string
		if err := rows.Scan(&p.ID, &p.ProviderName, &params, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if params != "" {
			p.Parameters = json.RawMessage(params)
		}
		list = append(list, p)
	}
	return list, nil
}
