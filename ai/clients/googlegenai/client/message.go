package client

import (
	"bttb/ai/core"

	"google.golang.org/genai"
)

// convertCoreMessagesToGeminiContents converts multiple core.Messages to Gemini Contents
// Simplified - only handles the last message for basic functionality
func convertCoreMessagesToGeminiContents(messages []*core.Message) []*genai.Content {
	if len(messages) == 0 {
		return nil
	}

	// For simplicity, just use the last message content
	// TODO: Implement proper conversation history handling
	lastMsg := messages[len(messages)-1]
	return genai.Text(lastMsg.Content)
}

// convertGeminiContentToCoreMessage converts Gemini Content to core.Message
// Simplified implementation
func convertGeminiContentToCoreMessage(content *genai.Content) *core.Message {
	role := core.UserMessageRole
	switch content.Role {
	case "model":
		role = core.AssistantMessageRole
	}

	msg := &core.Message{
		Role:    role,
		Content: "", // Will be filled from the response text
	}

	return msg
}
