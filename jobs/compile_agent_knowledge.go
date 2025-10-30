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

type CompileAgentKnowledgeJob struct {
	UserID  string
	AgentID string
}

func (j CompileAgentKnowledgeJob) Execute() error {
	// Gather conversation summaries for this user and agent
	summaries, err := models.ListSummariesByUserAndAgent(j.UserID, j.AgentID, 200)
	if err != nil {
		return err
	}

	// Gather user memories (including user info memory)
	memories, err := models.ListUserMemories(j.UserID, 200, j.AgentID)
	if err != nil {
		return err
	}

	// Build compiling prompt
	tokenLimit := utils.GetEnv("AGENT_KNOWLEDGE_TOKEN_LIMIT", "1200")
	systemPrompt := fmt.Sprintf(templates.CompileAgentKnowledgeRules, tokenLimit)

	// Prepare messages
	type simpleMsg struct{ Role, Content string }
	var prompt []simpleMsg
	prompt = append(prompt, simpleMsg{Role: "system", Content: systemPrompt})

	if len(summaries) > 0 {
		prompt = append(prompt, simpleMsg{Role: "system", Content: "Conversation summaries:"})
		for _, s := range summaries {
			if s.Summary != "" {
				prompt = append(prompt, simpleMsg{Role: "user", Content: s.Summary})
			}
		}
	}
	if len(memories) > 0 {
		prompt = append(prompt, simpleMsg{Role: "system", Content: "User memories:"})
		for _, m := range memories {
			if m.Memory != "" {
				prompt = append(prompt, simpleMsg{Role: "user", Content: m.Memory})
			}
		}
	}

	// Create provider
	apiKey := utils.GetEnv("OPENAI_API_KEY", "")
	if apiKey == "" {
		return fmt.Errorf("missing OPENAI_API_KEY")
	}
	discard := logr.Discard()
	provider := openai.NewProvider(&openai.ProviderOpts{APIKey: apiKey, Logger: &discard})
	if err := provider.UseModel(context.Background(), openaiModels.GPT5Mini); err != nil {
		return err
	}

	// Build core messages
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
	compiled := resp.Content
	if compiled == "" {
		return nil
	}

	// Upsert result
	_, err = models.UpsertAgentKnowledge(j.AgentID, j.UserID, compiled)
	return err
}

// Enqueue helper
func EnqueueCompileAgentKnowledge(userID, agentID string) {
	select {
	case JobQueue <- CompileAgentKnowledgeJob{UserID: userID, AgentID: agentID}:
	default:
	}
}
