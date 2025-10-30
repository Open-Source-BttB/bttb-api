package models

import (
	"bttb/db"
	"time"
)

type AgentKnowledge struct {
	ID              int64     `json:"id"`
	AgentID         string    `json:"agent_id"`
	UserID          string    `json:"user_id"`
	CompiledHistory string    `json:"compiled_history"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// GetAgentKnowledge fetches compiled knowledge for an (agent_id, user_id) pair
func GetAgentKnowledge(agentID, userID string) (*AgentKnowledge, error) {
	row := db.DB.QueryRow(`
        SELECT id, agent_id, user_id, compiled_history, created_at, updated_at
        FROM agents_knowledge
        WHERE agent_id = $1 AND user_id = $2
        LIMIT 1
    `, agentID, userID)

	var ak AgentKnowledge
	if err := row.Scan(&ak.ID, &ak.AgentID, &ak.UserID, &ak.CompiledHistory, &ak.CreatedAt, &ak.UpdatedAt); err != nil {
		return nil, err
	}
	return &ak, nil
}

// UpsertAgentKnowledge inserts or updates compiled history for (agent_id, user_id)
func UpsertAgentKnowledge(agentID, userID, compiledHistory string) (*AgentKnowledge, error) {
	row := db.DB.QueryRow(`
        INSERT INTO agents_knowledge (agent_id, user_id, compiled_history)
        VALUES ($1, $2, $3)
        ON CONFLICT (agent_id, user_id)
        DO UPDATE SET compiled_history = EXCLUDED.compiled_history, updated_at = NOW()
        RETURNING id, agent_id, user_id, compiled_history, created_at, updated_at
    `, agentID, userID, compiledHistory)

	var ak AgentKnowledge
	if err := row.Scan(&ak.ID, &ak.AgentID, &ak.UserID, &ak.CompiledHistory, &ak.CreatedAt, &ak.UpdatedAt); err != nil {
		return nil, err
	}
	return &ak, nil
}

// IsAgentKnowledgeFresh returns true if UpdatedAt is within ttlDays of now
func IsAgentKnowledgeFresh(ak *AgentKnowledge, ttlDays int) bool {
	if ak == nil {
		return false
	}
	if ttlDays <= 0 {
		return true
	}
	cutoff := time.Now().AddDate(0, 0, -ttlDays)
	return ak.UpdatedAt.After(cutoff) || ak.UpdatedAt.Equal(cutoff)
}
