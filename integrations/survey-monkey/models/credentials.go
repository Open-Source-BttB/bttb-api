package models

import (
	"bttb/db"
	"database/sql"
	"strings"
	"time"
)

const surveyMonkeyDefaultBaseURL = "https://api.surveymonkey.com/v3"

type Credential struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name,omitempty"`
	AccessToken    string     `json:"access_token,omitempty"`
	APIBaseURL     string     `json:"api_base_url"`
	IsActive       bool       `json:"is_active"`
	LastVerifiedAt *time.Time `json:"last_verified_at,omitempty"`
	LastVerifyErr  string     `json:"last_verify_error,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func normalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return surveyMonkeyDefaultBaseURL
	}
	return strings.TrimRight(baseURL, "/")
}

func maskToken(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if len(token) <= 8 {
		return "********"
	}
	return token[:10] + strings.Repeat("*", len(token)-8) + token[len(token)-10:]
}

func scanCredential(row *sql.Row) (*Credential, error) {
	var c Credential
	var name sql.NullString
	var lastVerifiedAt sql.NullTime
	var lastVerifyErr sql.NullString
	if err := row.Scan(
		&c.ID,
		&name,
		&c.AccessToken,
		&c.APIBaseURL,
		&c.IsActive,
		&lastVerifiedAt,
		&lastVerifyErr,
		&c.CreatedAt,
		&c.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if name.Valid {
		c.Name = strings.TrimSpace(name.String)
	}
	if lastVerifiedAt.Valid {
		c.LastVerifiedAt = &lastVerifiedAt.Time
	}
	if lastVerifyErr.Valid {
		c.LastVerifyErr = strings.TrimSpace(lastVerifyErr.String)
	}
	return &c, nil
}

// GetCredentialByAccessToken returns a credential by access_token, or sql.ErrNoRows if not found.
func GetCredentialByAccessToken(accessToken string) (*Credential, error) {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil, sql.ErrNoRows
	}
	row := db.DB.QueryRow(`
		SELECT id, name, access_token, api_base_url, is_active, last_verified_at, last_verify_error, created_at, updated_at
		FROM sm_credentials
		WHERE access_token = $1
		LIMIT 1
	`, accessToken)
	return scanCredential(row)
}

func UpsertCredential(id *int64, name, accessToken, apiBaseURL string) (*Credential, error) {
	name = strings.TrimSpace(name)
	accessToken = strings.TrimSpace(accessToken)
	apiBaseURL = normalizeBaseURL(apiBaseURL)
	if accessToken == "" {
		return nil, sql.ErrNoRows
	}
	var row *sql.Row
	if id != nil && *id > 0 {
		row = db.DB.QueryRow(`
			UPDATE sm_credentials
			SET name = $2,
				access_token = $3,
				api_base_url = $4,
				is_active = TRUE,
				last_verified_at = NOW(),
				last_verify_error = NULL,
				updated_at = NOW()
			WHERE id = $1
			RETURNING id, name, access_token, api_base_url, is_active, last_verified_at, last_verify_error, created_at, updated_at
		`, *id, name, accessToken, apiBaseURL)
	} else {
		// If credential with same access_token already exists, update it instead of inserting a new row.
		existing, err := GetCredentialByAccessToken(accessToken)
		if err == nil && existing != nil {
			row = db.DB.QueryRow(`
				UPDATE sm_credentials
				SET name = $2,
					access_token = $3,
					api_base_url = $4,
					is_active = TRUE,
					last_verified_at = NOW(),
					last_verify_error = NULL,
					updated_at = NOW()
				WHERE id = $1
				RETURNING id, name, access_token, api_base_url, is_active, last_verified_at, last_verify_error, created_at, updated_at
			`, existing.ID, name, accessToken, apiBaseURL)
		} else {
			row = db.DB.QueryRow(`
				INSERT INTO sm_credentials (name, access_token, api_base_url, is_active, last_verified_at, last_verify_error)
				VALUES ($1, $2, $3, TRUE, NOW(), NULL)
				RETURNING id, name, access_token, api_base_url, is_active, last_verified_at, last_verify_error, created_at, updated_at
			`, name, accessToken, apiBaseURL)
		}
	}
	return scanCredential(row)
}

func GetCredentialByID(id int64) (*Credential, error) {
	row := db.DB.QueryRow(`
		SELECT id, name, access_token, api_base_url, is_active, last_verified_at, last_verify_error, created_at, updated_at
		FROM sm_credentials
		WHERE id = $1
		LIMIT 1
	`, id)
	return scanCredential(row)
}

func GetCredentialByIDSafe(id int64, revealToken bool) (*Credential, error) {
	c, err := GetCredentialByID(id)
	if err != nil {
		return nil, err
	}
	if !revealToken {
		c.AccessToken = maskToken(c.AccessToken)
	}
	return c, nil
}

func ListActiveCredentialsSafe(revealToken bool) ([]Credential, error) {
	rows, err := db.DB.Query(`
		SELECT id, name, access_token, api_base_url, is_active, last_verified_at, last_verify_error, created_at, updated_at
		FROM sm_credentials
		WHERE is_active = TRUE
		ORDER BY id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Credential, 0)
	for rows.Next() {
		var c Credential
		var name sql.NullString
		var lastVerifiedAt sql.NullTime
		var lastVerifyErr sql.NullString
		if err := rows.Scan(
			&c.ID,
			&name,
			&c.AccessToken,
			&c.APIBaseURL,
			&c.IsActive,
			&lastVerifiedAt,
			&lastVerifyErr,
			&c.CreatedAt,
			&c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if name.Valid {
			c.Name = strings.TrimSpace(name.String)
		}
		if lastVerifiedAt.Valid {
			c.LastVerifiedAt = &lastVerifiedAt.Time
		}
		if lastVerifyErr.Valid {
			c.LastVerifyErr = strings.TrimSpace(lastVerifyErr.String)
		}
		if !revealToken {
			c.AccessToken = maskToken(c.AccessToken)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
