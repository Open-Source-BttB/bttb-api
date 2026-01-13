package models

import (
	"bttb/db"
	"database/sql"
	"fmt"
	"strings"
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

// scanMemory safely scans a memory row that may contain nullable agent/conversation IDs.
func scanMemory(scanner interface {
	Scan(dest ...interface{}) error
}) (Memory, error) {
	var m Memory
	var agentIDNS sql.NullString
	var convIDNS sql.NullString

	if err := scanner.Scan(&m.ID, &m.UserID, &agentIDNS, &convIDNS, &m.Memory, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return Memory{}, err
	}

	if agentIDNS.Valid {
		id := agentIDNS.String
		m.AgentID = &id
	}
	if convIDNS.Valid {
		id := convIDNS.String
		m.ConversationID = &id
	}
	return m, nil
}

// ListMemories fetches memories for a user filtered by level with pagination.
func ListMemories(userID, level, agentID, conversationID string, limit, offset int) ([]Memory, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}

	var query string
	var args []interface{}

	switch strings.ToLower(level) {
	case "user":
		query = `
            SELECT id, user_id, agent_id, conversation_id, memory,
                   created_at, updated_at
            FROM memories
            WHERE user_id = $1
              AND agent_id IS NULL
              AND conversation_id IS NULL
            ORDER BY created_at DESC
            LIMIT $2 OFFSET $3
        `
		args = []interface{}{userID, limit, offset}

	case "agent":
		query = `
            SELECT id, user_id, agent_id, conversation_id, memory,
                   created_at, updated_at
            FROM memories
            WHERE user_id = $1
              AND agent_id = $2
              AND conversation_id IS NULL
            ORDER BY created_at DESC
            LIMIT $3 OFFSET $4
        `
		args = []interface{}{userID, agentID, limit, offset}

	case "conversation":
		query = `
            SELECT id, user_id, agent_id, conversation_id, memory,
                   created_at, updated_at
            FROM memories
            WHERE user_id = $1
              AND conversation_id = $2
            ORDER BY created_at DESC
            LIMIT $3 OFFSET $4
        `
		args = []interface{}{userID, conversationID, limit, offset}

	default:
		return nil, fmt.Errorf("invalid level: %s", level)
	}

	rows, err := db.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Memory{}
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, nil
}

// SearchMemories searches all memories for a user by text (ILIKE), paginated.
func SearchMemories(userID, text string, limit, offset int) ([]Memory, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	like := "%" + text + "%"

	rows, err := db.DB.Query(`
        SELECT id, user_id, agent_id, conversation_id, memory, created_at, updated_at
        FROM memories
        WHERE user_id = $1
          AND memory ILIKE $2 
		  AND agent_id IS NULL
        ORDER BY created_at DESC
        LIMIT $3 OFFSET $4
    `, userID, like, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Memory{}
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, nil
}

// CreateMemory inserts a new memory for a user.
func CreateMemory(userID string, agentID, conversationID *string, memory string) (*Memory, error) {
	query := `
        INSERT INTO memories (user_id, agent_id, conversation_id, memory)
        VALUES ($1, $2, $3, $4)
        RETURNING id, user_id, agent_id, conversation_id, memory, created_at, updated_at
    `
	row := db.DB.QueryRow(query, userID, agentID, conversationID, memory)
	m, err := scanMemory(row)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdateMemory updates an existing memory content for a user.
func UpdateMemory(memoryID int64, userID, memory string) (*Memory, error) {
	query := `
        UPDATE memories
        SET memory = $1, updated_at = NOW()
        WHERE id = $2 AND user_id = $3
        RETURNING id, user_id, agent_id, conversation_id, memory, created_at, updated_at
    `
	row := db.DB.QueryRow(query, memory, memoryID, userID)
	m, err := scanMemory(row)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// DeleteMemory deletes a memory belonging to a user.
func DeleteMemory(memoryID int64, userID string) error {
	query := `
        DELETE FROM memories
        WHERE id = $1 AND user_id = $2
        RETURNING id
    `
	var deletedID int64
	if err := db.DB.QueryRow(query, memoryID, userID).Scan(&deletedID); err != nil {
		return err
	}
	return nil
}

// DeleteAllMemories deletes all memories for a user.
// Remove only user level memories, not agent or conversation level memories
// @param userID string
// @return An error if the memories are not deleted successfully
func DeleteAllMemories(userID string) error {
	_, err := db.DB.Exec(`
        DELETE FROM memories
        WHERE user_id = $1 AND agent_id IS NULL
    `, userID)
	return err
}

// GetMemoryByID fetches a single memory for a user.
func GetMemoryByID(memoryID int64, userID string) (*Memory, error) {
	query := `
        SELECT id, user_id, agent_id, conversation_id, memory, created_at, updated_at
        FROM memories
        WHERE id = $1 AND user_id = $2
    `
	row := db.DB.QueryRow(query, memoryID, userID)
	m, err := scanMemory(row)
	if err != nil {
		return nil, err
	}
	return &m, nil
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
