package psql

import (
	"bttb/ai/core"
	"bttb/db"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// GuestPostgresMemoryBackend stores trial chat in guest_chat_messages (no summarization).
type GuestPostgresMemoryBackend struct {
	conversationID string
}

func NewGuestPostgresMemoryBackend(guestConversationID string) *GuestPostgresMemoryBackend {
	return &GuestPostgresMemoryBackend{conversationID: guestConversationID}
}

func (p *GuestPostgresMemoryBackend) GetByID(id int64) (*core.Message, error) {
	row := db.DB.QueryRow(`
        SELECT id, guest_conversation_id, role, COALESCE(content, '') AS content,
               images, tool_calls, tool_result, metadata, error
        FROM guest_chat_messages
        WHERE id = $1
    `, id)
	return scanGuestMessageRow(row)
}

func (p *GuestPostgresMemoryBackend) Add(m ...*core.Message) error {
	for _, msg := range m {
		if msg == nil {
			continue
		}
		if err := p.AddOne(msg); err != nil {
			return err
		}
	}
	return nil
}

func (p *GuestPostgresMemoryBackend) AddOne(msg *core.Message) error {
	if msg == nil {
		return fmt.Errorf("nil message")
	}
	query := `
        INSERT INTO guest_chat_messages (guest_conversation_id, role, content, images, tool_calls, tool_result, metadata)
        VALUES ($1, $2, $3, $4, $5, $6, $7)
        RETURNING id
    `
	imagesJSON, _ := json.Marshal(msg.Images)
	toolCallsJSON, _ := json.Marshal(msg.ToolCalls)
	toolResultJSON, _ := json.Marshal(msg.ToolResult)
	metadataJSON, _ := json.Marshal(msg.Metadata)

	return db.DB.QueryRow(query,
		p.conversationID,
		string(msg.Role),
		msg.Content,
		nullIfEmptyJSON(imagesJSON),
		nullIfEmptyJSON(toolCallsJSON),
		nullIfEmptyJSON(toolResultJSON),
		nullIfEmptyJSON(metadataJSON),
	).Scan(&msg.ID)
}

func (p *GuestPostgresMemoryBackend) Update(m *core.Message) error {
	if m == nil || m.ID == 0 {
		return fmt.Errorf("invalid message: missing id")
	}
	imagesJSON, _ := json.Marshal(m.Images)
	toolCallsJSON, _ := json.Marshal(m.ToolCalls)
	toolResultJSON, _ := json.Marshal(m.ToolResult)
	metadataJSON, _ := json.Marshal(m.Metadata)

	var dbErr any
	if m.Error != nil {
		dbErr = m.Error.Error()
	} else {
		dbErr = nil
	}

	_, err := db.DB.Exec(`
        UPDATE guest_chat_messages
        SET role = $1, content = $2, images = $3, tool_calls = $4, tool_result = $5, metadata = $6, error = $7, updated_at = NOW()
        WHERE id = $8 AND guest_conversation_id = $9
    `,
		string(m.Role), m.Content,
		nullIfEmptyJSON(imagesJSON), nullIfEmptyJSON(toolCallsJSON),
		nullIfEmptyJSON(toolResultJSON), nullIfEmptyJSON(metadataJSON),
		dbErr, m.ID, p.conversationID,
	)
	return err
}

// GetMaxN returns all messages for this guest conversation (no summary injection).
func (p *GuestPostgresMemoryBackend) GetMaxN(n int) ([]*core.Message, error) {
	rows, err := db.DB.Query(`
		SELECT id, guest_conversation_id, role, content, images, tool_calls, tool_result, metadata
		FROM guest_chat_messages
		WHERE guest_conversation_id = $1
		ORDER BY created_at ASC
	`, p.conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []*core.Message{}
	for rows.Next() {
		msg, err := scanGuestMessageRows(rows)
		if err != nil {
			return nil, err
		}
		messages = append(messages, msg)
	}
	if n > 0 && len(messages) > n {
		messages = messages[len(messages)-n:]
	}
	return messages, rows.Err()
}

func (p *GuestPostgresMemoryBackend) Dump() ([]*core.Message, error) {
	return p.GetMaxN(0)
}

func (p *GuestPostgresMemoryBackend) Prune() {
	_, _ = db.DB.Exec(`DELETE FROM guest_chat_messages WHERE guest_conversation_id = $1`, p.conversationID)
}

var _ core.MemoryBackend = (*GuestPostgresMemoryBackend)(nil)

func scanGuestMessageRow(row *sql.Row) (*core.Message, error) {
	var m core.Message
	var role, content string
	var convID string
	var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
	var errText sql.NullString
	if err := row.Scan(&m.ID, &convID, &role, &content, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON, &errText); err != nil {
		return nil, err
	}
	m.ConversationID = convID
	m.Role = core.MessageRole(role)
	m.Content = content
	decodeGuestMessageJSON(&m, imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON)
	if errText.Valid && errText.String != "" {
		m.Error = errors.New(errText.String)
	}
	return &m, nil
}

func scanGuestMessageRows(rows *sql.Rows) (*core.Message, error) {
	var m core.Message
	var role, content string
	var convID string
	var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
	if err := rows.Scan(&m.ID, &convID, &role, &content, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON); err != nil {
		return nil, err
	}
	m.ConversationID = convID
	m.Role = core.MessageRole(role)
	m.Content = content
	decodeGuestMessageJSON(&m, imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON)
	return &m, nil
}

func decodeGuestMessageJSON(m *core.Message, imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString) {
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
}
