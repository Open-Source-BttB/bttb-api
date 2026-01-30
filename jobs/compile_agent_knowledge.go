package jobs

import (
	"bttb/ai/clients/openai"
	openaiModels "bttb/ai/clients/openai/models"
	"bttb/ai/core"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-logr/logr"
)

type CompileAgentKnowledgeJob struct {
	UserID  string
	AgentID string
}

func (j CompileAgentKnowledgeJob) Execute() error {

	// Build user information (name, age, sex)
	userInfo := []string{}
	if user, err := models.GetUserById(j.UserID); err == nil && user != nil {
		if user.FirstName != "" || user.LastName != "" {
			fullName := strings.TrimSpace(strings.TrimSpace(user.FirstName + " " + user.LastName))
			if fullName != "" {
				userInfo = append(userInfo, "Name: "+fullName)
			}
		}
		if user.Age != nil {
			userInfo = append(userInfo, "Age: "+strconv.Itoa(*user.Age))
		}
		if user.Sex != nil && *user.Sex != "" {
			userInfo = append(userInfo, "Sex: "+*user.Sex)
		}
	}

	// Fetch previous compiled history (if any) to avoid losing older context
	var priorSummary string
	var after *time.Time
	if ak, err := models.GetAgentKnowledge(j.AgentID, j.UserID); err == nil && ak != nil {
		priorSummary = strings.TrimSpace(ak.CompiledHistory)
		after = &ak.UpdatedAt
	} else if err != nil && err != sql.ErrNoRows {
		return err
	}

	// Gather fresh memories (newer than last compiled history when available)
	freshMemories, err := models.ListUserMemories(j.UserID, &j.AgentID, 200, after, nil)
	if err != nil {
		return err
	}
	// Always include a small recent window to reinforce context
	var recentBefore *time.Time
	if after != nil {
		recentBefore = after
	}
	recentMemories, err := models.ListUserMemories(j.UserID, &j.AgentID, 50, nil, recentBefore)
	if err != nil {
		return err
	}

	// Gather conversation summaries for this user and agent
	summaries, err := models.ListSummariesByUserAndAgent(j.UserID, j.AgentID, 200)
	if err != nil {
		return err
	}

	// Build compiling prompt
	tokenLimit := utils.GetEnv("AGENT_KNOWLEDGE_TOKEN_LIMIT", "1500")
	systemPrompt := fmt.Sprintf(templates.CompileAgentKnowledgeRules, tokenLimit)

	// Prepare messages
	type simpleMsg struct{ Role, Content string }
	var prompt []simpleMsg

	// First, provide the system prompt with all the instructions.
	prompt = append(prompt, simpleMsg{Role: "system", Content: systemPrompt})

	// Next, provide all user data in a single "user" message, for context.
	var userDataParts []string
	if len(userInfo) > 0 {
		userDataParts = append(userDataParts, "User personal information:\n"+strings.Join(userInfo, "\n"))
	}
	if priorSummary != "" {
		userDataParts = append(userDataParts, "Previous compiled history (keep, update, and extend):\n"+priorSummary)
	}
	if len(summaries) > 0 {
		lines := []string{}
		for _, s := range summaries {
			if s.Summary != "" {
				lines = append(lines, s.Summary)
			}
		}
		if len(lines) > 0 {
			userDataParts = append(userDataParts, "Conversation summaries:\n"+strings.Join(lines, "\n"))
		}
	}

	// Combine deduplication and formatting in a single loop for simplification
	memSeen := map[string]struct{}{}
	addMemories := func(memoriesList []models.Memory, label string) {
		lines := []string{}
		for _, m := range memoriesList {
			memText := strings.TrimSpace(m.Memory)
			if memText != "" {
				if _, exists := memSeen[memText]; !exists {
					lines = append(lines, memText)
					memSeen[memText] = struct{}{}
				}
			}
		}
		if len(lines) > 0 {
			userDataParts = append(userDataParts, label+":\n"+strings.Join(lines, "\n"))
		}
	}

	addMemories(freshMemories, "Fresh memories")
	addMemories(recentMemories, "Recent memories")

	if len(userDataParts) > 0 {
		// Provide all factual/contextual data as a single user message, after the system prompt.
		prompt = append(prompt, simpleMsg{Role: "user", Content: strings.Join(userDataParts, "\n\n")})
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
