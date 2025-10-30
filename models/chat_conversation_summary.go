package models

import (
	"bttb/db"
	"time"
)

type ChatConversationSummary struct {
	ID             int64     `json:"id"`
	ConversationID string    `json:"conversation_id"`
	Summary        string    `json:"summary"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func SaveConversationSummary(conversationID, summary string) (*ChatConversationSummary, error) {
	row := db.DB.QueryRow(`
        INSERT INTO chat_conversation_summaries (conversation_id, summary)
        VALUES ($1, $2)
        ON CONFLICT (conversation_id)
        DO UPDATE SET summary = EXCLUDED.summary, updated_at = NOW()
        RETURNING id, conversation_id, summary, created_at, updated_at
    `, conversationID, summary)
	var s ChatConversationSummary
	if err := row.Scan(&s.ID, &s.ConversationID, &s.Summary, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

func GetLatestConversationSummary(conversationID string) (*ChatConversationSummary, error) {
	row := db.DB.QueryRow(`
        SELECT id, conversation_id, summary, created_at, updated_at
        FROM chat_conversation_summaries
        WHERE conversation_id = $1
        ORDER BY created_at DESC
        LIMIT 1
    `, conversationID)
	var s ChatConversationSummary
	if err := row.Scan(&s.ID, &s.ConversationID, &s.Summary, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

// ListRecentSummariesByAgent returns the last N summaries across all conversations
// for a given agent_id, ordered by most recent first.
func ListRecentSummariesByAgent(agentID string, limit int) ([]ChatConversationSummary, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := db.DB.Query(`
        SELECT s.id, s.conversation_id, s.summary, s.created_at, s.updated_at
        FROM chat_conversation_summaries s
        JOIN chat_conversations c ON c.id = s.conversation_id
        WHERE c.agent_id = $1
        ORDER BY s.created_at DESC
        LIMIT $2
    `, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ChatConversationSummary{}
	for rows.Next() {
		var s ChatConversationSummary
		if err := rows.Scan(&s.ID, &s.ConversationID, &s.Summary, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, nil
}

// ListSummariesByUserAndAgent returns summaries for a given user and agent
func ListSummariesByUserAndAgent(userID string, agentID string, limit int) ([]ChatConversationSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.DB.Query(`
        SELECT s.id, s.conversation_id, s.summary, s.created_at, s.updated_at
        FROM chat_conversation_summaries s
        JOIN chat_conversations c ON c.id = s.conversation_id
        WHERE c.user_id = $1 AND c.agent_id = $2
        ORDER BY s.created_at DESC
        LIMIT $3
    `, userID, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ChatConversationSummary{}
	for rows.Next() {
		var s ChatConversationSummary
		if err := rows.Scan(&s.ID, &s.ConversationID, &s.Summary, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, nil
}
