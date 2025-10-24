package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type Memory struct {
	ID             int64     `json:"id"`
	UserID         string    `json:"user_id"`
	AgentID        *string   `json:"agent_id"`
	ConversationID *string   `json:"conversation_id"`
	Memory         string    `json:"memory"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// ListUserMemories returns the last N memories for a given user_id.
// If agentID is provided (non-empty), it includes records where agent_id matches
// or is NULL (user-level memories). Otherwise it returns all user memories.
func ListUserMemories(userID string, limit int, agentID string) ([]Memory, error) {
	if limit <= 0 {
		limit = 10
	}

	var rows *sql.Rows
	var err error

	if agentID != "" {
		rows, err = db.DB.Query(`
            SELECT id, user_id, agent_id, conversation_id, memory, created_at, updated_at
            FROM memories
            WHERE user_id = $1 AND (agent_id = $2 OR agent_id IS NULL)
            ORDER BY created_at DESC
            LIMIT $3
        `, userID, agentID, limit)
	} else {
		rows, err = db.DB.Query(`
            SELECT id, user_id, agent_id, conversation_id, memory, created_at, updated_at
            FROM memories
            WHERE user_id = $1
            ORDER BY created_at DESC
            LIMIT $2
        `, userID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Memory{}
	for rows.Next() {
		var m Memory
		var agentIDNS sql.NullString
		var convIDNS sql.NullString
		if err := rows.Scan(&m.ID, &m.UserID, &agentIDNS, &convIDNS, &m.Memory, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		if agentIDNS.Valid {
			s := agentIDNS.String
			m.AgentID = &s
		} else {
			m.AgentID = nil
		}
		if convIDNS.Valid {
			s := convIDNS.String
			m.ConversationID = &s
		} else {
			m.ConversationID = nil
		}
		items = append(items, m)
	}
	return items, nil
}
