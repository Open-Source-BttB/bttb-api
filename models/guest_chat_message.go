package models

import (
	"bttb/ai/core"
	"bttb/db"
	"database/sql"
	"encoding/json"
	"time"
)

// GuestChatMessage maps to guest_chat_messages (no summarization fields).
type GuestChatMessage struct {
	ID                   int64              `json:"id"`
	GuestConversationID  string             `json:"guest_conversation_id"`
	Role                 string             `json:"role"`
	Content              string             `json:"content"`
	Images               []*core.Image      `json:"images,omitempty"`
	ToolCalls            []*core.ToolCall   `json:"tool_calls,omitempty"`
	ToolResult           []*core.ToolResult `json:"tool_result,omitempty"`
	Metadata             *core.Metadata     `json:"metadata,omitempty"`
	Error                *string            `json:"error,omitempty"`
	CreatedAt            time.Time          `json:"created_at"`
	UpdatedAt            time.Time          `json:"updated_at"`
}

func (m *GuestChatMessage) Save() error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	if err := m.SaveTx(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (m *GuestChatMessage) SaveTx(tx *sql.Tx) error {
	query := `
		INSERT INTO guest_chat_messages (guest_conversation_id, role, content, images, tool_calls, tool_result, metadata, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at
	`
	imagesJSON, _ := json.Marshal(m.Images)
	toolCallsJSON, _ := json.Marshal(m.ToolCalls)
	toolResultJSON, _ := json.Marshal(m.ToolResult)
	metadataJSON, _ := json.Marshal(m.Metadata)

	return tx.QueryRow(query,
		m.GuestConversationID,
		m.Role,
		m.Content,
		guestNullIfEmptyJSON(imagesJSON),
		guestNullIfEmptyJSON(toolCallsJSON),
		guestNullIfEmptyJSON(toolResultJSON),
		guestNullIfEmptyJSON(metadataJSON),
		m.Error,
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
}

func ListGuestChatMessagesByConversation(guestConversationID string) ([]GuestChatMessage, error) {
	rows, err := db.DB.Query(`
		SELECT id, guest_conversation_id, role, content, images, tool_calls, tool_result, metadata, error, created_at, updated_at
		FROM guest_chat_messages
		WHERE guest_conversation_id = $1
		ORDER BY created_at ASC
	`, guestConversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []GuestChatMessage{}
	for rows.Next() {
		var m GuestChatMessage
		var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
		if err := rows.Scan(&m.ID, &m.GuestConversationID, &m.Role, &m.Content, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON, &m.Error, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		if imagesJSON.Valid && imagesJSON.String != "" {
			_ = json.Unmarshal([]byte(imagesJSON.String), &m.Images)
		}
		if toolCallsJSON.Valid && toolCallsJSON.String != "" {
			_ = json.Unmarshal([]byte(toolCallsJSON.String), &m.ToolCalls)
		}
		if toolResultJSON.Valid && toolResultJSON.String != "" {
			_ = json.Unmarshal([]byte(toolResultJSON.String), &m.ToolResult)
		}
		if metadataJSON.Valid && metadataJSON.String != "" {
			_ = json.Unmarshal([]byte(metadataJSON.String), &m.Metadata)
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func guestNullIfEmptyJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	trim := string(b)
	if trim == "null" || trim == "[]" || trim == "{}" || trim == "\"\"" {
		return nil
	}
	return trim
}
