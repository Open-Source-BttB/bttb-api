package models

import (
	"bttb/db"
	"database/sql"
	"fmt"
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

	// Prepare a statement to efficiently lookup user info
	userStmt, err := db.DB.Prepare(`
        SELECT id, first_name, last_name, age, sex
        FROM users
        WHERE id = $1
        LIMIT 1
    `)
	if err != nil {
		fmt.Println("Error preparing user statement:", err)
		// Just return what we have so far if we can't prep statement.
		return items, nil
	}
	defer userStmt.Close()

	// Query user info
	var uid, firstName, lastName, sex string
	var age sql.NullInt64
	err = userStmt.QueryRow(userID).Scan(&uid, &firstName, &lastName, &age, &sex)
	if err != nil {
		fmt.Println("Error querying user info:", err)
		return items, nil
	}

	// User data was pulled successfully and we append it to the return items.
	memStr := "User info:"
	if firstName != "" {
		memStr += " " + firstName
	}
	if age.Valid {
		memStr += ", Age " + fmt.Sprintf("%d", age.Int64)
	}
	if sex != "" {
		memStr += ", " + sex
	}

	userMemory := Memory{
		UserID:         uid,
		AgentID:        nil,
		ConversationID: nil,
		Memory:         memStr,
	}
	items = append(items, userMemory)

	return items, nil
}
