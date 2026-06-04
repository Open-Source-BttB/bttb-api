package services

import (
	"bttb/models"
	"bttb/templates"
	"strings"
)

const guestDemoPreamble = `
You are in a short anonymous trial session. The user has not signed in yet.
- Be welcoming and helpful; show what the product can do.
- Do not ask for or store personal data beyond what they share in this chat.
- Keep answers concise. This trial has limited messages.
- When appropriate, suggest creating an account to continue with full personalization and history.
`

// BuildGuestConversationInstructions builds a neutral system prompt without user profile or memories.
func BuildGuestConversationInstructions(conversation *models.ChatConversation) (string, error) {
	basePersonality := templates.GeneralSystemPrompt
	if ag, err := models.GetAgentByID(conversation.AgentID); err == nil && ag != nil {
		if ag.Personality != nil && strings.TrimSpace(*ag.Personality) != "" {
			basePersonality = *ag.Personality
		}
	}
	systemPrompt := templates.CombineRules(basePersonality, templates.FormattingRules)
	systemPrompt = systemPrompt + "\n\n" + strings.TrimSpace(guestDemoPreamble)
	return systemPrompt, nil
}
