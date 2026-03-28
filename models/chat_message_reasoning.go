package models

import (
	"bttb/db"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// ChatMessageReasoning stores UI-visible reasoning summary only (what we stream as
// response.reasoning_summary_*), not raw/full reasoning channels.
type ChatMessageReasoning struct {
	ID            int64     `json:"id"`
	UserID        string    `json:"user_id"`
	ChatMessageID int64     `json:"chat_message_id"`
	ReasoningText string    `json:"reasoning_text"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func UpsertChatMessageReasoning(userID string, chatMessageID int64, reasoningText string) (*ChatMessageReasoning, error) {
	if userID == "" {
		return nil, fmt.Errorf("userID is required")
	}
	if chatMessageID == 0 {
		return nil, fmt.Errorf("chatMessageID is required")
	}
	if reasoningText == "" {
		return nil, fmt.Errorf("reasoningText is required")
	}

	row := db.DB.QueryRow(`
		INSERT INTO chat_message_reasonings (user_id, chat_message_id, reasoning_text)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, chat_message_id)
		DO UPDATE SET reasoning_text = EXCLUDED.reasoning_text, updated_at = NOW()
		RETURNING id, user_id, chat_message_id, reasoning_text, created_at, updated_at
	`, userID, chatMessageID, reasoningText)

	var r ChatMessageReasoning
	if err := row.Scan(&r.ID, &r.UserID, &r.ChatMessageID, &r.ReasoningText, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

// GetChatMessageReasoningsByMessageIDs returns a map[chat_message_id]reasoning_text for the given user.
func GetChatMessageReasoningsByMessageIDs(userID string, chatMessageIDs []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if userID == "" || len(chatMessageIDs) == 0 {
		return out, nil
	}

	rows, err := db.DB.Query(`
		SELECT chat_message_id, reasoning_text
		FROM chat_message_reasonings
		WHERE user_id = $1 AND chat_message_id = ANY($2)
	`, userID, pq.Array(chatMessageIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var mid int64
		var txt string
		if err := rows.Scan(&mid, &txt); err != nil {
			return nil, err
		}
		out[mid] = txt
	}
	return out, nil
}

