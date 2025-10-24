package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type Agent struct {
	ID            string    `json:"id"`
	CreatorID     *string   `json:"creator_id,omitempty"`
	Name          string    `json:"name"`
	Description   *string   `json:"description,omitempty"`
	Personality   *string   `json:"personality,omitempty"`
	IsStock       bool      `json:"is_stock"`
	IsPublic      bool      `json:"is_public"`
	IsMarketplace bool      `json:"is_marketplace"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Save inserts a new agent
func (a *Agent) Save() error {
	query := `
		INSERT INTO agents (creator_id, name, description, personality, is_stock, is_public, is_marketplace)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at
	`

	var creatorIDParam sql.NullString
	if a.CreatorID != nil && *a.CreatorID != "" {
		creatorIDParam = sql.NullString{String: *a.CreatorID, Valid: true}
	}

	var descriptionParam sql.NullString
	if a.Description != nil && *a.Description != "" {
		descriptionParam = sql.NullString{String: *a.Description, Valid: true}
	}

	var personalityParam sql.NullString
	if a.Personality != nil && *a.Personality != "" {
		personalityParam = sql.NullString{String: *a.Personality, Valid: true}
	}

	row := db.DB.QueryRow(query, creatorIDParam, a.Name, descriptionParam, personalityParam, a.IsStock, a.IsPublic, a.IsMarketplace)
	return row.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
}

// Update modifies mutable agent fields
func (a *Agent) Update() error {
	query := `
		UPDATE agents
		SET name = COALESCE($1, name),
			description = $2,
			personality = $3,
			is_public = $4,
			is_marketplace = $5,
			updated_at = NOW()
		WHERE id = $6
		RETURNING updated_at
	`

	var nameParam sql.NullString
	if a.Name != "" {
		nameParam = sql.NullString{String: a.Name, Valid: true}
	}

	var descriptionParam sql.NullString
	if a.Description != nil && *a.Description != "" {
		descriptionParam = sql.NullString{String: *a.Description, Valid: true}
	}

	var personalityParam sql.NullString
	if a.Personality != nil && *a.Personality != "" {
		personalityParam = sql.NullString{String: *a.Personality, Valid: true}
	}

	row := db.DB.QueryRow(query, nameParam, descriptionParam, personalityParam, a.IsPublic, a.IsMarketplace, a.ID)
	return row.Scan(&a.UpdatedAt)
}

// Delete removes an agent by id
func (a *Agent) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM agents WHERE id = $1`, a.ID)
	return err
}

// GetAgentByID fetches an agent by id
func GetAgentByID(id string) (*Agent, error) {
	row := db.DB.QueryRow(`
		SELECT id, creator_id, name, description, personality, is_stock, is_public, is_marketplace, created_at, updated_at
		FROM agents
		WHERE id = $1
	`, id)

	var a Agent
	var creator sql.NullString
	var description sql.NullString
	var personality sql.NullString
	if err := row.Scan(&a.ID, &creator, &a.Name, &description, &personality, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	if creator.Valid {
		v := creator.String
		a.CreatorID = &v
	}
	if description.Valid {
		v := description.String
		a.Description = &v
	}
	if personality.Valid {
		v := personality.String
		a.Personality = &v
	}
	return &a, nil
}

// ListAgentsForUser lists stock, public, and user-created agents
func ListAgentsForUser(userID string, limit int) ([]Agent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.DB.Query(`
		SELECT id, creator_id, name, description, personality, is_stock, is_public, is_marketplace, created_at, updated_at
		FROM agents
		WHERE is_stock = true OR is_public = true OR creator_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Agent{}
	for rows.Next() {
		var a Agent
		var creator sql.NullString
		var description sql.NullString
		var personality sql.NullString
		if err := rows.Scan(&a.ID, &creator, &a.Name, &description, &personality, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		if creator.Valid {
			v := creator.String
			a.CreatorID = &v
		}
		if description.Valid {
			v := description.String
			a.Description = &v
		}
		if personality.Valid {
			v := personality.String
			a.Personality = &v
		}
		list = append(list, a)
	}
	return list, nil
}
