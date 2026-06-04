package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"time"
)

// GuestChatConversation is an anonymous trial conversation (separate from chat_conversations).
type GuestChatConversation struct {
	ID             string          `json:"id"`
	GuestSessionID string          `json:"guest_session_id"`
	AgentID        string          `json:"agent_id"`
	Name           string          `json:"name"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	Agent          *Agent          `json:"agent,omitempty"`
}

func (c *GuestChatConversation) SaveTx(tx *sql.Tx) error {
	query := `
		INSERT INTO guest_chat_conversations (guest_session_id, agent_id, name, metadata)
		VALUES ($1, $2, $3, $4::jsonb)
		RETURNING id, created_at, updated_at, metadata
	`
	var nameParam sql.NullString
	if c.Name != "" {
		nameParam = sql.NullString{String: c.Name, Valid: true}
	}
	var metadataParam any
	if len(c.Metadata) == 0 {
		metadataParam = nil
	} else {
		metadataParam = c.Metadata
	}
	row := tx.QueryRow(query, c.GuestSessionID, c.AgentID, nameParam, metadataParam)
	var metaBytes []byte
	if err := row.Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt, &metaBytes); err != nil {
		return err
	}
	if len(metaBytes) > 0 {
		c.Metadata = json.RawMessage(metaBytes)
	}
	return nil
}

func GetGuestChatConversationByID(id string) (*GuestChatConversation, error) {
	row := db.DB.QueryRow(`
		SELECT id, guest_session_id, agent_id, name, metadata, created_at, updated_at
		FROM guest_chat_conversations
		WHERE id = $1
	`, id)
	return scanGuestChatConversation(row)
}

func GetGuestChatConversationForSessionAndAgent(guestSessionID, agentID string) (*GuestChatConversation, error) {
	row := db.DB.QueryRow(`
		SELECT id, guest_session_id, agent_id, name, metadata, created_at, updated_at
		FROM guest_chat_conversations
		WHERE guest_session_id = $1 AND agent_id = $2
		LIMIT 1
	`, guestSessionID, agentID)
	return scanGuestChatConversation(row)
}

// GetOrCreateGuestChatConversation returns an existing guest+agent conversation or creates one.
// The second return value is true when a new row was inserted.
func GetOrCreateGuestChatConversation(guestSessionID, agentID, name string, metadata json.RawMessage) (*GuestChatConversation, bool, error) {
	existing, err := GetGuestChatConversationForSessionAndAgent(guestSessionID, agentID)
	if err == nil {
		return existing, false, nil
	}
	if err != sql.ErrNoRows {
		return nil, false, err
	}

	conv := &GuestChatConversation{
		GuestSessionID: guestSessionID,
		AgentID:        agentID,
		Name:           name,
		Metadata:       metadata,
	}

	tx, err := db.DB.Begin()
	if err != nil {
		return nil, false, err
	}

	if err := conv.SaveTx(tx); err != nil {
		_ = tx.Rollback()
		if IsUniqueConstraintError(err) {
			existing, fetchErr := GetGuestChatConversationForSessionAndAgent(guestSessionID, agentID)
			if fetchErr != nil {
				return nil, false, fetchErr
			}
			return existing, false, nil
		}
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return conv, true, nil
}

func scanGuestChatConversation(row *sql.Row) (*GuestChatConversation, error) {
	var c GuestChatConversation
	var nameParam sql.NullString
	var metaBytes []byte
	if err := row.Scan(&c.ID, &c.GuestSessionID, &c.AgentID, &nameParam, &metaBytes, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	if nameParam.Valid {
		c.Name = nameParam.String
	}
	if len(metaBytes) > 0 {
		c.Metadata = json.RawMessage(metaBytes)
	}
	return &c, nil
}
