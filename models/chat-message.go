package models

import (
	"bttb/ai/core"
	"bttb/db"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/lib/pq"
)

// ChatMessage maps to chat_messages
type ChatMessage struct {
	ID             int64              `json:"id"`
	ConversationID string             `json:"conversation_id"`
	Role           string             `json:"role"`
	Content        string             `json:"content"`
	Reasoning      *string            `json:"reasoning,omitempty"`
	Summarized     bool               `json:"summarized"`
	SummarizedAt   *time.Time         `json:"summarized_at,omitempty"`
	Images         []*core.Image      `json:"images,omitempty"`
	ToolCalls      []*core.ToolCall   `json:"tool_calls,omitempty"`
	ToolResult     []*core.ToolResult `json:"tool_result,omitempty"`
	Metadata       *core.Metadata     `json:"metadata,omitempty"`
	Error          *string            `json:"error,omitempty"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
}

func (m *ChatMessage) Save() error {
	query := `
		INSERT INTO chat_messages (conversation_id, role, content, summarized, summarized_at, images, tool_calls, tool_result, metadata, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at
	`

	imagesJSON, _ := json.Marshal(m.Images)
	toolCallsJSON, _ := json.Marshal(m.ToolCalls)
	toolResultJSON, _ := json.Marshal(m.ToolResult)
	metadataJSON, _ := json.Marshal(m.Metadata)

	var createdAt, updatedAt time.Time
	row := db.DB.QueryRow(query,
		m.ConversationID,
		m.Role,
		m.Content,
		m.Summarized,
		m.SummarizedAt,
		nullIfEmptyJSON(imagesJSON),
		nullIfEmptyJSON(toolCallsJSON),
		nullIfEmptyJSON(toolResultJSON),
		nullIfEmptyJSON(metadataJSON),
		m.Error,
	)
	if err := row.Scan(&m.ID, &createdAt, &updatedAt); err != nil {
		return err
	}
	m.CreatedAt = createdAt
	m.UpdatedAt = updatedAt
	return nil
}

// SaveTx inserts a new chat_messages row within the provided transaction.
func (m *ChatMessage) SaveTx(tx *sql.Tx) error {
	query := `
        INSERT INTO chat_messages (conversation_id, role, content, summarized, summarized_at, images, tool_calls, tool_result, metadata, error)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
        RETURNING id, created_at, updated_at
    `

	imagesJSON, _ := json.Marshal(m.Images)
	toolCallsJSON, _ := json.Marshal(m.ToolCalls)
	toolResultJSON, _ := json.Marshal(m.ToolResult)
	metadataJSON, _ := json.Marshal(m.Metadata)

	var createdAt, updatedAt time.Time
	row := tx.QueryRow(query,
		m.ConversationID,
		m.Role,
		m.Content,
		m.Summarized,
		m.SummarizedAt,
		nullIfEmptyJSON(imagesJSON),
		nullIfEmptyJSON(toolCallsJSON),
		nullIfEmptyJSON(toolResultJSON),
		nullIfEmptyJSON(metadataJSON),
		m.Error,
	)
	if err := row.Scan(&m.ID, &createdAt, &updatedAt); err != nil {
		return err
	}
	m.CreatedAt = createdAt
	m.UpdatedAt = updatedAt
	return nil
}

// GetLatestAssistantChatMessageID returns the highest id among assistant messages in a conversation.
func GetLatestAssistantChatMessageID(conversationID string) (int64, error) {
	row := db.DB.QueryRow(`
		SELECT id FROM chat_messages
		WHERE conversation_id = $1 AND role = $2
		ORDER BY id DESC
		LIMIT 1
	`, conversationID, "assistant")
	var id int64
	if err := row.Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func GetChatMessageByID(id int64) (*ChatMessage, error) {
	query := `
		SELECT id, conversation_id, role, content, summarized, summarized_at, images, tool_calls, tool_result, metadata, error, created_at, updated_at
		FROM chat_messages WHERE id = $1
	`
	row := db.DB.QueryRow(query, id)
	var m ChatMessage
	var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
	if err := row.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Summarized, &m.SummarizedAt, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON, &m.Error, &m.CreatedAt, &m.UpdatedAt); err != nil {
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
	return &m, nil
}

// ListUnsummarized returns unsummarized messages for a conversation ordered by created_at ASC
func ListUnsummarized(conversationID string, limit int) ([]*ChatMessage, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := db.DB.Query(`
        SELECT id, conversation_id, role, content, summarized, summarized_at, images, tool_calls, tool_result, metadata, error, created_at, updated_at
        FROM chat_messages
        WHERE conversation_id = $1 AND summarized = FALSE
        ORDER BY created_at ASC
        LIMIT $2
    `, conversationID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*ChatMessage{}
	for rows.Next() {
		var m ChatMessage
		var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Summarized, &m.SummarizedAt, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON, &m.Error, &m.CreatedAt, &m.UpdatedAt); err != nil {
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
		out = append(out, &m)
	}
	return out, nil
}

// MarkSummarized marks messages by id as summarized and sets summarized_at
func MarkSummarized(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	query := `
        UPDATE chat_messages
        SET summarized = TRUE, summarized_at = NOW(), updated_at = NOW()
        WHERE id = ANY($1)
    `
	_, err := db.DB.Exec(query, pq.Array(ids))
	return err
}

func ListChatMessagesByConversation(conversationID string, limit int, offset int) ([]ChatMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	query := `
		SELECT id, conversation_id, role, content, summarized, summarized_at, images, tool_calls, tool_result, metadata, error, created_at, updated_at
		FROM chat_messages
		WHERE conversation_id = $1
		ORDER BY created_at ASC
		`
	/* LIMIT $2 OFFSET $3 */
	rows, err := db.DB.Query(query, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ChatMessage{}
	for rows.Next() {
		var m ChatMessage
		var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Summarized, &m.SummarizedAt, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON, &m.Error, &m.CreatedAt, &m.UpdatedAt); err != nil {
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
	return list, nil
}

// AttachReasoningForUser populates ChatMessage.Reasoning for any messages that have stored reasoning for this user.
func AttachReasoningForUser(userID string, msgs []ChatMessage) ([]ChatMessage, error) {
	if userID == "" || len(msgs) == 0 {
		return msgs, nil
	}
	ids := make([]int64, 0, len(msgs))
	for _, m := range msgs {
		if m.ID != 0 {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return msgs, nil
	}
	rm, err := GetChatMessageReasoningsByMessageIDs(userID, ids)
	if err != nil {
		return nil, err
	}
	if len(rm) == 0 {
		return msgs, nil
	}
	for i := range msgs {
		if txt, ok := rm[msgs[i].ID]; ok && txt != "" {
			tt := txt
			msgs[i].Reasoning = &tt
		}
	}
	return msgs, nil
}

func (m *ChatMessage) Update() error {
	query := `
		UPDATE chat_messages
		SET role = $1,
			content = $2,
			summarized = $3,
			summarized_at = $4,
			images = $5,
			tool_calls = $6,
			tool_result = $7,
			metadata = $8,
			error = $9,
			updated_at = NOW()
		WHERE id = $10
		RETURNING updated_at
	`
	imagesJSON, _ := json.Marshal(m.Images)
	toolCallsJSON, _ := json.Marshal(m.ToolCalls)
	toolResultJSON, _ := json.Marshal(m.ToolResult)
	metadataJSON, _ := json.Marshal(m.Metadata)

	row := db.DB.QueryRow(query,
		m.Role,
		m.Content,
		m.Summarized,
		m.SummarizedAt,
		nullIfEmptyJSON(imagesJSON),
		nullIfEmptyJSON(toolCallsJSON),
		nullIfEmptyJSON(toolResultJSON),
		nullIfEmptyJSON(metadataJSON),
		m.Error,
		m.ID,
	)
	return row.Scan(&m.UpdatedAt)
}

func (m *ChatMessage) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM chat_messages WHERE id = $1`, m.ID)
	return err
}

// local helper mirroring psql backend behavior
func nullIfEmptyJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	if string(b) == "null" || string(b) == "[]" || string(b) == "{}" || string(b) == "\"\"" {
		return nil
	}
	return string(b)
}
