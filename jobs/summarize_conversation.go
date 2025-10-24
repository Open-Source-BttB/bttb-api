package jobs

import (
	"bttb/ai/clients/openai"
	openaiModels "bttb/ai/clients/openai/models"
	"bttb/ai/core"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
	"context"
	"fmt"

	"github.com/go-logr/logr"
)

type SummarizeConversationJob struct {
	ConversationID string
}

func (j SummarizeConversationJob) Execute() error {
	// Gather existing latest summary
	latest, _ := models.GetLatestConversationSummary(j.ConversationID)
	// Get unsummarized messages
	unsum, err := models.ListUnsummarized(j.ConversationID, 1000)
	if err != nil {
		return err
	}
	if len(unsum) == 0 {
		return nil
	}

	// Build summarization prompt
	tokenLimit := utils.GetEnv("SUMMARY_TOKEN_LIMIT", "400")
	systemPrompt := fmt.Sprintf(templates.SummarizeRules, tokenLimit)

	fmt.Println("systemPrompt", systemPrompt)

	var existingSummary string
	if latest != nil {
		existingSummary = latest.Summary
	}

	// Create provider
	apiKey := utils.GetEnv("OPENAI_API_KEY", "")
	if apiKey == "" {
		return fmt.Errorf("missing OPENAI_API_KEY")
	}
	// Provider requires a non-nil logger; use a discard logger for background job
	discard := logr.Discard()
	provider := openai.NewProvider(&openai.ProviderOpts{APIKey: apiKey, Logger: &discard})
	if err := provider.UseModel(context.Background(), openaiModels.GPT5Mini); err != nil {
		return err
	}

	// Prepare messages: system + existing summary + unsummarized messages
	type simpleMsg struct{ Role, Content string }
	prompt := []simpleMsg{{Role: "system", Content: systemPrompt}}
	if existingSummary != "" {
		prompt = append(prompt, simpleMsg{Role: "system", Content: "Existing summary:" + existingSummary})
	}
	for _, m := range unsum {
		role := "user"
		if m.Role != "" {
			role = m.Role
		}
		prompt = append(prompt, simpleMsg{Role: role, Content: m.Content})
	}

	// Build core.GenerateOptions messages
	coreMsgs := make([]*core.Message, 0, len(prompt))
	for _, p := range prompt {
		role := core.UserMessageRole
		switch p.Role {
		case "system":
			role = core.SystemMessageRole
		case "assistant":
			role = core.AssistantMessageRole
		}
		coreMsgs = append(coreMsgs, &core.Message{Role: role, Content: p.Content})
	}
	resp, err := provider.Generate(context.Background(), &core.GenerateOptions{Messages: coreMsgs})
	if err != nil {
		return err
	}

	summary := resp.Content
	if summary == "" {
		return nil
	}

	// Save summary
	if _, err := models.SaveConversationSummary(j.ConversationID, summary); err != nil {
		return err
	}
	// Mark messages summarized
	ids := make([]int64, 0, len(unsum))
	for _, m := range unsum {
		ids = append(ids, m.ID)
	}
	if err := models.MarkSummarized(ids); err != nil {
		return err
	}
	return nil
}

// Enqueue helper
func EnqueueSummarizeConversation(conversationID string) {
	select {
	case JobQueue <- SummarizeConversationJob{ConversationID: conversationID}:
	default:
	}
}
