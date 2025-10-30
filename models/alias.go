package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type Alias struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type"`
	Alias     string    `json:"alias"`
	EntityID  string    `json:"entity_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func ResolveAlias(aliasType, alias string) (string, error) {
	var entityID string
	err := db.DB.QueryRow(`
        SELECT entity_id
        FROM aliases
        WHERE type = $1 AND alias = $2
        LIMIT 1
    `, aliasType, alias).Scan(&entityID)
	if err != nil {
		return "", err
	}
	return entityID, nil
}

func UpsertAlias(aliasType, alias, entityID string) (*Alias, error) {
	// Try update first
	var rowID int64
	err := db.DB.QueryRow(`
        SELECT id FROM aliases WHERE type = $1 AND alias = $2 LIMIT 1
    `, aliasType, alias).Scan(&rowID)
	if err == nil {
		if _, err := db.DB.Exec(`
            UPDATE aliases SET entity_id = $1, updated_at = NOW() WHERE id = $2
        `, entityID, rowID); err != nil {
			return nil, err
		}
		var a Alias
		if err := db.DB.QueryRow(`
            SELECT id, type, alias, entity_id, created_at, updated_at FROM aliases WHERE id = $1
        `, rowID).Scan(&a.ID, &a.Type, &a.Alias, &a.EntityID, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		return &a, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	// Insert new
	var a Alias
	if err := db.DB.QueryRow(`
        INSERT INTO aliases (type, alias, entity_id)
        VALUES ($1, $2, $3)
        RETURNING id, type, alias, entity_id, created_at, updated_at
    `, aliasType, alias, entityID).Scan(&a.ID, &a.Type, &a.Alias, &a.EntityID, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}
