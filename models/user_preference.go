package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type UserPreference struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	PreferenceKey   string    `json:"preference_key"`
	PreferenceValue string    `json:"preference_value"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Upsert inserts or updates a user preference by (user_id, preference_key)
func UpsertUserPreference(userID string, key string, value string) (*UserPreference, error) {
	row := db.DB.QueryRow(`
		INSERT INTO user_preferences (user_id, preference_key, preference_value)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, preference_key)
		DO UPDATE SET preference_value = EXCLUDED.preference_value, updated_at = NOW()
		RETURNING id, user_id, preference_key, preference_value, created_at, updated_at
	`, userID, key, value)
	var up UserPreference
	if err := row.Scan(&up.ID, &up.UserID, &up.PreferenceKey, &up.PreferenceValue, &up.CreatedAt, &up.UpdatedAt); err != nil {
		return nil, err
	}
	return &up, nil
}

// UpsertUserPreferenceTx is the transactional version of UpsertUserPreference
func UpsertUserPreferenceTx(tx *sql.Tx, userID string, key string, value string) (*UserPreference, error) {
	row := tx.QueryRow(`
		INSERT INTO user_preferences (user_id, preference_key, preference_value)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, preference_key)
		DO UPDATE SET preference_value = EXCLUDED.preference_value, updated_at = NOW()
		RETURNING id, user_id, preference_key, preference_value, created_at, updated_at
	`, userID, key, value)
	var up UserPreference
	if err := row.Scan(&up.ID, &up.UserID, &up.PreferenceKey, &up.PreferenceValue, &up.CreatedAt, &up.UpdatedAt); err != nil {
		return nil, err
	}
	return &up, nil
}

// GetUserPreference fetches a single preference for a user by key
func GetUserPreference(userID string, key string) (*UserPreference, error) {
	row := db.DB.QueryRow(`
		SELECT id, user_id, preference_key, preference_value, created_at, updated_at
		FROM user_preferences
		WHERE user_id = $1 AND preference_key = $2
	`, userID, key)
	var up UserPreference
	if err := row.Scan(&up.ID, &up.UserID, &up.PreferenceKey, &up.PreferenceValue, &up.CreatedAt, &up.UpdatedAt); err != nil {
		return nil, err
	}
	return &up, nil
}

// ListUserPreferences lists preferences for a user (limited)
func ListUserPreferences(userID string, limit int) ([]UserPreference, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := db.DB.Query(`
		SELECT id, preference_key, preference_value
		FROM user_preferences
		WHERE user_id = $1
		ORDER BY updated_at DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []UserPreference{}
	for rows.Next() {
		var up UserPreference
		if err := rows.Scan(&up.ID, &up.PreferenceKey, &up.PreferenceValue); err != nil {
			return nil, err
		}
		items = append(items, up)
	}
	return items, nil
}

// DeleteUserPreference removes a preference by (user_id, key)
func DeleteUserPreference(userID string, key string) error {
	_, err := db.DB.Exec(`
		DELETE FROM user_preferences
		WHERE user_id = $1 AND preference_key = $2
	`, userID, key)
	return err
}
