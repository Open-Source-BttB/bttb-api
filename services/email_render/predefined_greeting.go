package email_render

import (
	"bttb/models"
	"bttb/utils"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

var (
	llmSemOnce sync.Once
	llmSem     chan struct{}
)

func initLLMSem() {
	n := utils.GetEnvAsInt("EMAIL_LLM_CONCURRENCY", 50)
	if n <= 0 {
		n = 10
	}
	llmSem = make(chan struct{}, n)
}

func greetingMemoriesLimit() int {
	n := utils.GetEnvAsInt("EMAIL_LLM_MEMORIES_LIMIT", 10)
	if n <= 0 {
		return 10
	}
	return n
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	// 8 bytes (16 hex chars) is plenty to avoid collisions here.
	return hex.EncodeToString(sum[:8])
}

func renderAIGreeting(ctx context.Context, user *models.User, aiOpts predefinedAIOptions, disableCache bool) string {
	name := strings.TrimSpace(user.FirstName)
	if name == "" {
		name = strings.TrimSpace(user.LastName)
	}
	if name == "" {
		name = "there"
	}

	effectiveSystem := strings.TrimSpace(aiOpts.SystemPrompt)
	if effectiveSystem == "" {
		// Safety net: should not happen because defaults exist, but keep behavior stable.
		def, _ := predefinedAIDefaults(TemplateKeyAIPersonalizedGreeting)
		effectiveSystem = def.SystemPrompt
	}

	ml := greetingMemoriesLimit()
	cacheTemplateKey := fmt.Sprintf("%s|mem=%t|ml=%d|p=%s", TemplateKeyAIPersonalizedGreeting, aiOpts.UseMemories, ml, shortHash(effectiveSystem))

	// Daily cache (per user + prompt/options)
	cacheDate := time.Now().UTC()
	if !disableCache {
		if cached, ok, err := models.GetEmailRenderCache(ctx, user.ID, cacheTemplateKey, cacheDate); err == nil && ok && strings.TrimSpace(cached) != "" {
			return cached
		}
	}

	// If no API key, fallback.
	apiKey := utils.GetEnv("OPENAI_API_KEY", "")
	if apiKey == "" {
		return `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">Hi ` + html.EscapeString(name) + `, hope you're having a great day.</div>`
	}

	llmSemOnce.Do(initLLMSem)
	select {
	case llmSem <- struct{}{}:
		defer func() { <-llmSem }()
	default:
		// Saturated: don't block sends; fallback.
		return `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">Hi ` + html.EscapeString(name) + `, hope you're having a great day.</div>`
	}

	timeoutMs := utils.GetEnvAsInt("EMAIL_LLM_TIMEOUT_MS", 15000)
	if timeoutMs <= 0 {
		timeoutMs = 15000
	}
	cctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	memText := "(memories disabled)"
	if aiOpts.UseMemories {
		memories, _ := models.ListMemories(user.ID, "user", "", "", ml, 0)
		var memLines []string
		for _, m := range memories {
			s := strings.TrimSpace(m.Memory)
			if s != "" {
				memLines = append(memLines, "- "+s)
			}
		}
		memText = strings.Join(memLines, "\n")
		if memText == "" {
			memText = "(no memories)"
		}
	}

	model := utils.GetEnv("EMAIL_GREETING_MODEL", "gpt-4o-mini")
	client := openai.NewClient(option.WithAPIKey(apiKey))

	// Keep the user message neutral so custom system prompts (e.g. "tell a joke")
	// aren't overridden by a hard-coded "write a greeting" instruction.
	userMsg := fmt.Sprintf(
		"Recipient name: %s\n\nMemories:\n%s\n\nReturn the final text only (no markdown).",
		name, memText,
	)

	resp, err := client.Chat.Completions.New(cctx, openai.ChatCompletionNewParams{
		Model: openai.ChatModel(model),
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(effectiveSystem),
			openai.UserMessage(userMsg),
		},
	})
	if err != nil || len(resp.Choices) == 0 {
		if err != nil {
			log.Printf("email_render greeting LLM failed for user %s: %v", user.ID, err)
		}
		return `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">Hi ` + html.EscapeString(name) + `, hope you're having a great day.</div>`
	}

	text := strings.TrimSpace(resp.Choices[0].Message.Content)
	if text == "" {
		return `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">Hi ` + html.EscapeString(name) + `, hope you're having a great day.</div>`
	}

	htmlBlock := `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">` + html.EscapeString(text) + `</div>`
	if !disableCache {
		_ = models.PutEmailRenderCache(ctx, user.ID, cacheTemplateKey, cacheDate, htmlBlock)
	}
	return htmlBlock
}
