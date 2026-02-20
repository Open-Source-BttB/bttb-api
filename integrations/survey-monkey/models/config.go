package models

import (
	"bttb/db"
	"database/sql"
	"strings"
	"time"
)

type OrganizationConfig struct {
	ID           int64     `json:"id"`
	Organization string    `json:"organization"`
	AppName      *string   `json:"app_name,omitempty"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"client_secret"`
	AccessToken  string    `json:"access_token"`
	APIBaseURL   string    `json:"api_base_url"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func GetOrganizationConfig(organization string) (*OrganizationConfig, error) {
	org := strings.TrimSpace(strings.ToLower(organization))
	if org == "" {
		org = "default"
	}

	row := db.DB.QueryRow(`
		SELECT id, organization, app_name, client_id, client_secret, access_token, api_base_url, is_active, created_at, updated_at
		FROM sm_organization_configs
		WHERE LOWER(TRIM(organization)) = $1
		LIMIT 1
	`, org)

	var cfg OrganizationConfig
	var appName sql.NullString
	if err := row.Scan(
		&cfg.ID,
		&cfg.Organization,
		&appName,
		&cfg.ClientID,
		&cfg.ClientSecret,
		&cfg.AccessToken,
		&cfg.APIBaseURL,
		&cfg.IsActive,
		&cfg.CreatedAt,
		&cfg.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if appName.Valid {
		cfg.AppName = &appName.String
	}
	return &cfg, nil
}

func ListActiveOrganizationConfigs() ([]OrganizationConfig, error) {
	rows, err := db.DB.Query(`
		SELECT id, organization, app_name, client_id, client_secret, access_token, api_base_url, is_active, created_at, updated_at
		FROM sm_organization_configs
		WHERE is_active = TRUE
		ORDER BY organization
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	configs := make([]OrganizationConfig, 0)
	for rows.Next() {
		var cfg OrganizationConfig
		var appName sql.NullString
		if err := rows.Scan(
			&cfg.ID,
			&cfg.Organization,
			&appName,
			&cfg.ClientID,
			&cfg.ClientSecret,
			&cfg.AccessToken,
			&cfg.APIBaseURL,
			&cfg.IsActive,
			&cfg.CreatedAt,
			&cfg.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if appName.Valid {
			cfg.AppName = &appName.String
		}
		configs = append(configs, cfg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(configs) == 0 {
		return nil, sql.ErrNoRows
	}
	return configs, nil
}
