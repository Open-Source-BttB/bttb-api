package psql

import (
	"bttb/ai/core"
	"bttb/db"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// PostgresMemoryBackend implements core.MemoryBackend using a Postgres table.
type PostgresMemoryBackend struct {
	tableName      string
	conversationID string
}

// NewPostgresMemoryBackend creates a new Postgres-backed memory store. If tableName is empty,
// it defaults to "agent_messages". The constructor ensures the table exists.
func NewPostgresMemoryBackend(conversationID string) *PostgresMemoryBackend {
	tableName := "chat_messages"
	pm := &PostgresMemoryBackend{tableName: tableName, conversationID: conversationID}
	return pm
}

func (p *PostgresMemoryBackend) GetByID(id int64) (*core.Message, error) {
	query := fmt.Sprintf(`
        SELECT id, conversation_id, role, COALESCE(content, '') AS content,
               images, tool_calls, tool_result, metadata, error
        FROM %s
        WHERE id = $1
    `, p.tableName)

	row := db.DB.QueryRow(query, id)

	var m core.Message
	var role string
	var content string
	var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
	var errText sql.NullString

	if err := row.Scan(&m.ID, &m.ConversationID, &role, &content, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON, &errText); err != nil {
		return nil, err
	}

	m.Role = core.MessageRole(role)
	m.Content = content

	if imagesJSON.Valid && imagesJSON.String != "" {
		var images []*core.Image
		if err := json.Unmarshal([]byte(imagesJSON.String), &images); err != nil {
			return nil, err
		}
		m.Images = images
	}

	if toolCallsJSON.Valid && toolCallsJSON.String != "" {
		var toolCalls []*core.ToolCall
		if err := json.Unmarshal([]byte(toolCallsJSON.String), &toolCalls); err != nil {
			return nil, err
		}
		m.ToolCalls = toolCalls
	}

	if toolResultJSON.Valid && toolResultJSON.String != "" {
		var toolResult []*core.ToolResult
		if err := json.Unmarshal([]byte(toolResultJSON.String), &toolResult); err != nil {
			return nil, err
		}
		m.ToolResult = toolResult
	}

	if metadataJSON.Valid && metadataJSON.String != "" {
		var metadata *core.Metadata
		if err := json.Unmarshal([]byte(metadataJSON.String), &metadata); err != nil {
			return nil, err
		}
		m.Metadata = metadata
	}

	if errText.Valid && errText.String != "" {
		m.Error = errors.New(errText.String)
	} else {
		m.Error = nil
	}

	return &m, nil
}

// Add inserts one or more messages into the database.
func (p *PostgresMemoryBackend) Add(m ...*core.Message) error {
	if len(m) == 0 {
		return nil
	}

	query := fmt.Sprintf(`
        INSERT INTO %s (conversation_id, role, content, images, tool_calls, tool_result, metadata)
        VALUES ($1, $2, $3, $4, $5, $6, $7)
        RETURNING id
    `, p.tableName)

	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, msg := range m {
		if msg == nil {
			continue
		}

		imagesJSON, err := json.Marshal(msg.Images)
		if err != nil {
			return err
		}
		toolCallsJSON, err := json.Marshal(msg.ToolCalls)
		if err != nil {
			return err
		}
		toolResultJSON, err := json.Marshal(msg.ToolResult)
		if err != nil {
			return err
		}
		metadataJSON, err := json.Marshal(msg.Metadata)
		if err != nil {
			return err
		}

		err = stmt.QueryRow(
			msg.ConversationID,
			string(msg.Role),
			msg.Content,
			nullIfEmptyJSON(imagesJSON),
			nullIfEmptyJSON(toolCallsJSON),
			nullIfEmptyJSON(toolResultJSON),
			nullIfEmptyJSON(metadataJSON),
		).Scan(&msg.ID)
		if err != nil {
			return err
		}
		return nil
	}

	return fmt.Errorf("no messages added")
}

// AddOne inserts a single message into chat_messages and scans the new id back into msg.ID.
func (p *PostgresMemoryBackend) AddOne(msg *core.Message) error {
	if msg == nil {
		return fmt.Errorf("nil message")
	}

	query := fmt.Sprintf(`
        INSERT INTO %s (conversation_id, role, content, images, tool_calls, tool_result, metadata)
        VALUES ($1, $2, $3, $4, $5, $6, $7)
        RETURNING id
    `, p.tableName)

	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	imagesJSON, err := json.Marshal(msg.Images)
	if err != nil {
		return err
	}
	toolCallsJSON, err := json.Marshal(msg.ToolCalls)
	if err != nil {
		return err
	}
	toolResultJSON, err := json.Marshal(msg.ToolResult)
	if err != nil {
		return err
	}
	metadataJSON, err := json.Marshal(msg.Metadata)
	if err != nil {
		return err
	}

	return stmt.QueryRow(
		msg.ConversationID,
		string(msg.Role),
		msg.Content,
		nullIfEmptyJSON(imagesJSON),
		nullIfEmptyJSON(toolCallsJSON),
		nullIfEmptyJSON(toolResultJSON),
		nullIfEmptyJSON(metadataJSON),
	).Scan(&msg.ID)
}

// Update updates a single message row in chat_messages by id (and optionally conversation_id if provided).
// It updates role, content, images, tool_calls, tool_result, metadata and bumps updated_at.
func (p *PostgresMemoryBackend) Update(m *core.Message) error {
	if m == nil || m.ID == 0 {
		return fmt.Errorf("invalid message: missing id")
	}

	query := fmt.Sprintf(`
        UPDATE %s
        SET role = $1,
            content = $2,
            images = $3,
            tool_calls = $4,
            tool_result = $5,
            metadata = $6,
            error = $7,
            updated_at = NOW()
        WHERE id = $8%s
    `, p.tableName, func() string {
		if m.ConversationID != "" {
			return " AND conversation_id = $9"
		}
		return ""
	}())

	imagesJSON, err := json.Marshal(m.Images)
	if err != nil {
		return err
	}
	toolCallsJSON, err := json.Marshal(m.ToolCalls)
	if err != nil {
		return err
	}
	toolResultJSON, err := json.Marshal(m.ToolResult)
	if err != nil {
		return err
	}
	metadataJSON, err := json.Marshal(m.Metadata)
	if err != nil {
		return err
	}

	var dbErr any
	if m.Error != nil {
		dbErr = m.Error.Error()
	} else {
		dbErr = nil
	}

	if m.ConversationID != "" {
		_, err = db.DB.Exec(query,
			string(m.Role),
			m.Content,
			nullIfEmptyJSON(imagesJSON),
			nullIfEmptyJSON(toolCallsJSON),
			nullIfEmptyJSON(toolResultJSON),
			nullIfEmptyJSON(metadataJSON),
			dbErr,
			m.ID,
			m.ConversationID,
		)
		return err
	}

	_, err = db.DB.Exec(query,
		string(m.Role),
		m.Content,
		nullIfEmptyJSON(imagesJSON),
		nullIfEmptyJSON(toolCallsJSON),
		nullIfEmptyJSON(toolResultJSON),
		nullIfEmptyJSON(metadataJSON),
		dbErr,
		m.ID,
	)
	return err
}

// GetMaxN returns up to the last N messages in chronological order (oldest first).
func (p *PostgresMemoryBackend) GetMaxN(n int) ([]*core.Message, error) {
	if n <= 0 {
		return []*core.Message{}, nil
	}

	// Mirror array backend behavior: earliest N messages in chronological order
	// Strategy: prepend latest summary (if exists) as a system message, then
	// return only unsummarized messages. This keeps the prompt compact.

	// 1) Latest summary
	var messages []*core.Message
	// if latest, err := models.GetLatestConversationSummary(p.conversationID); err == nil && latest != nil && latest.Summary != "" {
	// 	messages = append(messages, &core.Message{
	// 		ConversationID: p.conversationID,
	// 		Role:           core.SystemMessageRole,
	// 		Content:        latest.Summary,
	// 	})
	// }

	// 2) Unsummarized messages
	rows, err := db.DB.Query(fmt.Sprintf(`
		SELECT id, conversation_id, role, content, images, tool_calls, tool_result, metadata
		FROM %s
		WHERE conversation_id = $1 AND summarized = FALSE
		ORDER BY created_at ASC
	`, p.tableName), p.conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var conversationID string
		var role string
		var content string
		var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString

		if err := rows.Scan(&id, &conversationID, &role, &content, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON); err != nil {
			return nil, err
		}

		msg := &core.Message{
			ID:             id,
			ConversationID: conversationID,
			Role:           core.MessageRole(role),
			Content:        content,
		}

		// Deserialize optional fields
		if imagesJSON.Valid && imagesJSON.String != "" {
			var images []*core.Image
			if err := json.Unmarshal([]byte(imagesJSON.String), &images); err != nil {
				return nil, err
			}
			msg.Images = images
		}
		if toolCallsJSON.Valid && toolCallsJSON.String != "" {
			var toolCalls []*core.ToolCall
			if err := json.Unmarshal([]byte(toolCallsJSON.String), &toolCalls); err != nil {
				return nil, err
			}
			msg.ToolCalls = toolCalls
		}
		if toolResultJSON.Valid && toolResultJSON.String != "" {
			var toolResult []*core.ToolResult
			if err := json.Unmarshal([]byte(toolResultJSON.String), &toolResult); err != nil {
				return nil, err
			}
			msg.ToolResult = toolResult
		}
		if metadataJSON.Valid && metadataJSON.String != "" {
			var metadata *core.Metadata
			if err := json.Unmarshal([]byte(metadataJSON.String), &metadata); err != nil {
				return nil, err
			}
			msg.Metadata = metadata
		}

		messages = append(messages, msg)
	}

	return messages, nil
}

// Dump returns all messages in chronological order.
func (p *PostgresMemoryBackend) Dump() ([]*core.Message, error) {
	query := fmt.Sprintf(`
        SELECT id, conversation_id, role, content, images, tool_calls, tool_result, metadata
        FROM %s
        ORDER BY created_at ASC
    `, p.tableName)

	rows, err := db.DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []*core.Message{}
	for rows.Next() {
		var id int64
		var conversationID string
		var role string
		var content string
		var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString

		if err := rows.Scan(&id, &conversationID, &role, &content, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON); err != nil {
			return nil, err
		}

		msg := &core.Message{
			ID:             id,
			ConversationID: conversationID,
			Role:           core.MessageRole(role),
			Content:        content,
		}

		if imagesJSON.Valid && imagesJSON.String != "" {
			var images []*core.Image
			if err := json.Unmarshal([]byte(imagesJSON.String), &images); err != nil {
				return nil, err
			}
			msg.Images = images
		}
		if toolCallsJSON.Valid && toolCallsJSON.String != "" {
			var toolCalls []*core.ToolCall
			if err := json.Unmarshal([]byte(toolCallsJSON.String), &toolCalls); err != nil {
				return nil, err
			}
			msg.ToolCalls = toolCalls
		}
		if toolResultJSON.Valid && toolResultJSON.String != "" {
			var toolResult []*core.ToolResult
			if err := json.Unmarshal([]byte(toolResultJSON.String), &toolResult); err != nil {
				return nil, err
			}
			msg.ToolResult = toolResult
		}
		if metadataJSON.Valid && metadataJSON.String != "" {
			var metadata *core.Metadata
			if err := json.Unmarshal([]byte(metadataJSON.String), &metadata); err != nil {
				return nil, err
			}
			msg.Metadata = metadata
		}

		messages = append(messages, msg)
	}

	return messages, nil
}

// Prune deletes all rows from the table.
func (p *PostgresMemoryBackend) Prune() {
	query := fmt.Sprintf(`DELETE FROM %s`, p.tableName)
	_, _ = db.DB.Exec(query)
}

// nullIfEmptyJSON returns nil if the JSON marshaled bytes represent an empty array or object,
// which allows storing NULL instead of '[]'/'{}' in optional columns.
func nullIfEmptyJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	// Allow empty arrays/objects to be NULL as well
	trim := string(b)
	if trim == "null" || trim == "[]" || trim == "{}" || trim == "\"\"" {
		return nil
	}
	return trim
}

// Compile-time check that PostgresMemoryBackend satisfies the interface
var _ core.MemoryBackend = (*PostgresMemoryBackend)(nil)
