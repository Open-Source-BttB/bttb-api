package models

import (
	"bttb/db"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type Agent struct {
	ID            string    `json:"id"`
	CreatorID     *string   `json:"creator_id,omitempty"`
	Name          string    `json:"name"`
	Description   *string   `json:"description,omitempty"`
	Personality   *string   `json:"personality,omitempty"`
	Intro         *string   `json:"intro,omitempty"`
	IsStock       bool      `json:"is_stock"`
	IsPublic      bool      `json:"is_public"`
	IsMarketplace bool      `json:"is_marketplace"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Save inserts a new agent
func (a *Agent) Save() error {
	query := `
        INSERT INTO agents (creator_id, name, description, personality, intro, is_stock, is_public, is_marketplace)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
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

	var introParam sql.NullString
	if a.Intro != nil && *a.Intro != "" {
		introParam = sql.NullString{String: *a.Intro, Valid: true}
	}

	row := db.DB.QueryRow(query, creatorIDParam, a.Name, descriptionParam, personalityParam, introParam, a.IsStock, a.IsPublic, a.IsMarketplace)
	return row.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
}

// Update modifies mutable agent fields
func (a *Agent) Update() error {
	query := `
		UPDATE agents
		SET name = COALESCE($1, name),
			description = $2,
			personality = $3,
            intro = $4,
            is_public = $5,
            is_marketplace = $6,
			updated_at = NOW()
        WHERE id = $7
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

	var introParam sql.NullString
	if a.Intro != nil && *a.Intro != "" {
		introParam = sql.NullString{String: *a.Intro, Valid: true}
	}

	row := db.DB.QueryRow(query, nameParam, descriptionParam, personalityParam, introParam, a.IsPublic, a.IsMarketplace, a.ID)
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
        SELECT id, creator_id, name, description, personality, intro, is_stock, is_public, is_marketplace, created_at, updated_at
		FROM agents
		WHERE id = $1
	`, id)

	var a Agent
	var creator sql.NullString
	var description sql.NullString
	var personality sql.NullString
	var intro sql.NullString
	if err := row.Scan(&a.ID, &creator, &a.Name, &description, &personality, &intro, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt); err != nil {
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
	if intro.Valid {
		v := intro.String
		a.Intro = &v
	}
	return &a, nil
}

// ListAgentsForUser lists stock, public, and user-created agents
func ListAgentsForUser(userID string, limit int) ([]Agent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.DB.Query(`
        SELECT id, creator_id, name, description, personality, intro, is_stock, is_public, is_marketplace, created_at, updated_at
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
		var intro sql.NullString
		if err := rows.Scan(&a.ID, &creator, &a.Name, &description, &personality, &intro, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt); err != nil {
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
		if intro.Valid {
			v := intro.String
			a.Intro = &v
		}
		list = append(list, a)
	}
	return list, nil
}

// ListAgentsFiltered lists agents filtered by inclusion flags. If all flags are false,
// callers should prefer ListAgentsForUser.
func ListAgentsFiltered(userID string, includeStock bool, includeMarketplace bool, includeMine bool, limit int) ([]Agent, error) {
	if limit <= 0 {
		limit = 50
	}

	conditions := []string{}
	args := []any{}
	paramIndex := 1

	if includeStock {
		conditions = append(conditions, "is_stock = TRUE")
	}
	if includeMarketplace {
		conditions = append(conditions, "is_marketplace = TRUE")
	}
	if includeMine {
		conditions = append(conditions, fmt.Sprintf("creator_id = $%d", paramIndex))
		args = append(args, userID)
		paramIndex++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE (" + strings.Join(conditions, " OR ") + ")"
	}

	query := fmt.Sprintf(`
        SELECT id, creator_id, name, description, personality, intro, is_stock, is_public, is_marketplace, created_at, updated_at
        FROM agents
        %s
        ORDER BY created_at DESC
        LIMIT $%d
    `, whereClause, paramIndex)

	args = append(args, limit)

	rows, err := db.DB.Query(query, args...)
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
		var intro sql.NullString
		if err := rows.Scan(&a.ID, &creator, &a.Name, &description, &personality, &intro, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt); err != nil {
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
		if intro.Valid {
			v := intro.String
			a.Intro = &v
		}
		list = append(list, a)
	}
	return list, nil
}
