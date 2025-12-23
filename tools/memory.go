package tools

import (
	"bttb/db"
	"context"
	"errors"
	"log"
	"regexp"
	"strings"
)

const MemoryToolName string = "store_memory"
const MemoryToolDescription string = "Store important information about the user for future reference. Use this tool BOTH when the user explicitly asks you to remember something (e.g., 'remember this', 'save this') AND proactively when the user shares important personal information, preferences, goals, health details, or any facts worth remembering. Choose memory_type='user' for global facts that persist everywhere; choose memory_type='conversation' for session-specific context."

// MemoryJSONSchema defines arguments the LLM should provide when calling this tool.
// Intentionally keeps schema simple and explicit so it is reliably called.
const MemoryJSONSchema string = `{
  "title": "` + MemoryToolName + `",
  "description": "` + MemoryToolDescription + `",
  "type": "object",
  "properties": {
    "memory_type": {
      "type": "string",
      "description": "Where to store: 'user' for global user facts that persist across all conversations, 'conversation' for context specific to this session only",
      "enum": ["user", "conversation"]
    },
    "memory": {
      "type": "string",
      "description": "The memory content to store. Keep it concise and factual (e.g., 'Vegetarian', 'Exercises Mon/Wed/Fri', 'Goal: improve prayer consistency'). Focus on the key information that will be useful for future interactions."
    }
  },
  "required": ["memory_type", "memory"],
  "additionalProperties": false
}`

type memoryParams struct {
	MemoryType string `json:"memory_type"`
	Memory     string `json:"memory"`
}

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool {
	return uuidRegex.MatchString(s)
}

// StoreMemory inserts a new memory row. Returns a basic acknowledgment payload.
func StoreMemory(ctx context.Context, args *memoryParams) (interface{}, error) {
	log.Println("StoreMemory called with args:", args)
	log.Println("ctx:", ctx)
	if args == nil {
		return nil, errors.New("missing arguments")
	}
	memType := strings.ToLower(strings.TrimSpace(args.MemoryType))
	if memType == "" {
		memType = "user"
	}
	if memType != "user" && memType != "conversation" {
		return nil, errors.New("memory_type must be 'user' or 'conversation'")
	}
	// Resolve user_id from context
	var userID string
	if v, ok := ctx.Value("user_id").(string); ok && isUUID(strings.TrimSpace(v)) {
		userID = strings.TrimSpace(v)
	}
	if !isUUID(userID) {
		return nil, errors.New("user_id is required")
	}
	memory := strings.TrimSpace(args.Memory)
	if memory == "" {
		return nil, errors.New("memory is required")
	}

	// Trim overly long memories to keep storage sane (simple guardrail)
	if len(memory) > 4000 {
		memory = memory[:4000]
	}

	var agentID interface{}
	if memType == "conversation" {
		if v, ok := ctx.Value("agent_id").(string); ok && isUUID(strings.TrimSpace(v)) {
			agentID = strings.TrimSpace(v)
		} else {
			agentID = nil
		}
	}

	var conversationID interface{}
	if memType == "conversation" {
		if v, ok := ctx.Value("conversation_id").(string); ok && isUUID(strings.TrimSpace(v)) {
			conversationID = strings.TrimSpace(v)
		} else {
			conversationID = nil
		}
	}

	// For conversation type, ensure we have context ids
	if memType == "conversation" {
		if agentID == nil || conversationID == nil {
			return nil, errors.New("conversation context missing (agent_id or conversation_id)")
		}
	}

	_, err := db.DB.ExecContext(ctx, `
        INSERT INTO memories (user_id, agent_id, conversation_id, memory)
        VALUES ($1, $2, $3, $4)
    `, userID, agentID, conversationID, memory)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"status": "saved",
	}, nil
}
