package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"time"
)

type ChatConversation struct {
	ID        string          `json:"id"`
	UserID    string          `json:"user_id"`
	AgentID   string          `json:"agent_id"`
	FolderID  *string         `json:"folder_id,omitempty"`
	Name      string          `json:"name"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
	Agent     *Agent          `json:"agent,omitempty"`
}

// Save inserts a new chat_conversations row. If AgentID is empty, it fabricates
// a valid UUID via gen_random_uuid() in Postgres.
func (c *ChatConversation) Save() error {
	query := `
		INSERT INTO chat_conversations (user_id, agent_id, folder_id, name, metadata)
        VALUES ($1, COALESCE($2::uuid, gen_random_uuid()), $3, $4, $5::jsonb)
		RETURNING id, agent_id, created_at, updated_at, metadata
	`

	var agentIDParam any
	if c.AgentID == "" {
		agentIDParam = nil
	} else {
		agentIDParam = c.AgentID
	}

	var nameParam sql.NullString
	if c.Name != "" {
		nameParam = sql.NullString{String: c.Name, Valid: true}
	}

	var folderIDParam sql.NullString
	if c.FolderID != nil && *c.FolderID != "" {
		folderIDParam = sql.NullString{String: *c.FolderID, Valid: true}
	}

	// Metadata: pass NULL when empty to avoid invalid ::jsonb on empty string
	var metadataParam any
	if len(c.Metadata) == 0 {
		metadataParam = nil
	} else {
		metadataParam = c.Metadata
	}

	row := db.DB.QueryRow(query, c.UserID, agentIDParam, folderIDParam, nameParam, metadataParam)
	var metaBytes []byte
	if err := row.Scan(&c.ID, &c.AgentID, &c.CreatedAt, &c.UpdatedAt, &metaBytes); err != nil {
		return err
	}
	if len(metaBytes) > 0 {
		c.Metadata = json.RawMessage(metaBytes)
	}
	return nil
}

// SaveTx inserts a new chat_conversations row within the provided transaction.
// Mirrors Save() but executes via the given sql.Tx.
func (c *ChatConversation) SaveTx(tx *sql.Tx) error {
	query := `
        INSERT INTO chat_conversations (user_id, agent_id, folder_id, name, metadata)
        VALUES ($1, COALESCE($2::uuid, gen_random_uuid()), $3, $4, $5::jsonb)
        RETURNING id, agent_id, created_at, updated_at, metadata
    `

	var agentIDParam any
	if c.AgentID == "" {
		agentIDParam = nil
	} else {
		agentIDParam = c.AgentID
	}

	var nameParam sql.NullString
	if c.Name != "" {
		nameParam = sql.NullString{String: c.Name, Valid: true}
	}

	var folderIDParam sql.NullString
	if c.FolderID != nil && *c.FolderID != "" {
		folderIDParam = sql.NullString{String: *c.FolderID, Valid: true}
	}

	var metadataParam any
	if len(c.Metadata) == 0 {
		metadataParam = nil
	} else {
		metadataParam = c.Metadata
	}

	row := tx.QueryRow(query, c.UserID, agentIDParam, folderIDParam, nameParam, metadataParam)
	var metaBytes []byte
	if err := row.Scan(&c.ID, &c.AgentID, &c.CreatedAt, &c.UpdatedAt, &metaBytes); err != nil {
		return err
	}
	if len(metaBytes) > 0 {
		c.Metadata = json.RawMessage(metaBytes)
	}
	return nil
}

// Update updates mutable fields and bumps updated_at
func (c *ChatConversation) Update() error {
	query := `
        UPDATE chat_conversations
        SET agent_id = COALESCE($1::uuid, agent_id),
            folder_id = $2,
            name = $3,
            metadata = COALESCE($4::jsonb, metadata),
            updated_at = NOW()
        WHERE id = $5
        RETURNING updated_at
    `

	var agentIDParam any
	if c.AgentID == "" {
		agentIDParam = nil
	} else {
		agentIDParam = c.AgentID
	}

	var nameParam sql.NullString
	if c.Name != "" {
		nameParam = sql.NullString{String: c.Name, Valid: true}
	}

	var folderIDParam sql.NullString
	if c.FolderID != nil && *c.FolderID != "" {
		folderIDParam = sql.NullString{String: *c.FolderID, Valid: true}
	}

	var metadataParam any
	if len(c.Metadata) == 0 {
		metadataParam = nil
	} else {
		metadataParam = c.Metadata
	}
	row := db.DB.QueryRow(query, agentIDParam, folderIDParam, nameParam, metadataParam, c.ID)
	return row.Scan(&c.UpdatedAt)
}

// Delete removes a conversation by id
func (c *ChatConversation) Delete() error {
	query := `
		DELETE FROM chat_conversations
		WHERE id = $1
	`
	_, err := db.DB.Exec(query, c.ID)
	return err
}

// MoveToFolder moves a conversation under a new folder or to root if folderID is nil/empty
func (c *ChatConversation) MoveToFolder(folderID *string) error {
	var folder sql.NullString
	if folderID != nil && *folderID != "" {
		folder = sql.NullString{String: *folderID, Valid: true}
	}
	row := db.DB.QueryRow(`
        UPDATE chat_conversations SET folder_id = $1, updated_at = NOW() WHERE id = $2 RETURNING updated_at
    `, folder, c.ID)
	return row.Scan(&c.UpdatedAt)
}

// GetChatConversationByID fetches a conversation by id
func GetChatConversationByID(id string) (*ChatConversation, error) {
	query := `
		SELECT id, user_id, agent_id, folder_id, name, metadata, created_at, updated_at
		FROM chat_conversations
		WHERE id = $1
	`
	row := db.DB.QueryRow(query, id)
	var c ChatConversation
	var nameParam sql.NullString
	var folderID sql.NullString
	var metaBytes []byte
	if err := row.Scan(&c.ID, &c.UserID, &c.AgentID, &folderID, &nameParam, &metaBytes, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	if nameParam.Valid {
		n := nameParam.String
		c.Name = n
	}
	if folderID.Valid {
		f := folderID.String
		c.FolderID = &f
	}
	if len(metaBytes) > 0 {
		c.Metadata = json.RawMessage(metaBytes)
	}
	return &c, nil
}

// GetChatConversationsByUserID lists conversations for a user
func GetChatConversationsByUserID(userID string, limit int) ([]ChatConversation, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, user_id, agent_id, folder_id, name, metadata, created_at, updated_at
		FROM chat_conversations
		WHERE user_id = $1
		ORDER BY updated_at DESC
		LIMIT $2
	`
	rows, err := db.DB.Query(query, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ChatConversation{}
	for rows.Next() {
		var c ChatConversation
		var nameParam sql.NullString
		var folderID sql.NullString
		var metaBytes []byte
		if err := rows.Scan(&c.ID, &c.UserID, &c.AgentID, &folderID, &nameParam, &metaBytes, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if nameParam.Valid {
			n := nameParam.String
			c.Name = n
		}
		if folderID.Valid {
			f := folderID.String
			c.FolderID = &f
		}
		if len(metaBytes) > 0 {
			c.Metadata = json.RawMessage(metaBytes)
		}
		list = append(list, c)
	}
	return list, nil
}

// GetAgentConversations lists conversations for a given agent and user
func GetAgentConversations(userID string, agentID string, limit int) ([]ChatConversation, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, user_id, agent_id, folder_id, name, metadata, created_at, updated_at
        FROM chat_conversations
        WHERE user_id = $1 AND agent_id = $2
        ORDER BY updated_at DESC
        LIMIT $3
    `
	rows, err := db.DB.Query(query, userID, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ChatConversation{}
	for rows.Next() {
		var c ChatConversation
		var nameParam sql.NullString
		var folderID sql.NullString
		var metaBytes []byte
		if err := rows.Scan(&c.ID, &c.UserID, &c.AgentID, &folderID, &nameParam, &metaBytes, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if nameParam.Valid {
			n := nameParam.String
			c.Name = n
		}
		if folderID.Valid {
			f := folderID.String
			c.FolderID = &f
		}
		if len(metaBytes) > 0 {
			c.Metadata = json.RawMessage(metaBytes)
		}
		list = append(list, c)
	}
	return list, nil
}
