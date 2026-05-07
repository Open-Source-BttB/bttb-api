package email_render

import (
	"bttb/models"
	"bttb/utils"
	"context"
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

func renderAIGreeting(ctx context.Context, user *models.User) string {
	name := strings.TrimSpace(user.FirstName)
	if name == "" {
		name = "there"
	}

	// Daily cache
	cacheDate := time.Now().UTC()
	if cached, ok, err := models.GetEmailRenderCache(ctx, user.ID, "ai-personalized-greeting", cacheDate); err == nil && ok && strings.TrimSpace(cached) != "" {
		return cached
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

	memories, _ := models.ListMemories(user.ID, "user", "", "", 10, 0)
	var memLines []string
	for _, m := range memories {
		s := strings.TrimSpace(m.Memory)
		if s != "" {
			memLines = append(memLines, "- "+s)
		}
	}
	memText := strings.Join(memLines, "\n")
	if memText == "" {
		memText = "(no memories)"
	}

	model := utils.GetEnv("EMAIL_GREETING_MODEL", "gpt-4o-mini")
	client := openai.NewClient(option.WithAPIKey(apiKey))

	system := "Write a personal encouragement to the user that includes a verse that you think is related to them personally and encourage / ask them if they want to jump in and discuss their spiritual journey. No emojis. No markdown."
	userMsg := fmt.Sprintf("Recipient first name: %s\nMemories:\n%s\n\nWrite the greeting text only.", name, memText)

	resp, err := client.Chat.Completions.New(cctx, openai.ChatCompletionNewParams{
		Model: openai.ChatModel(model),
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(system),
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
	_ = models.PutEmailRenderCache(ctx, user.ID, "ai-personalized-greeting", cacheDate, htmlBlock)
	return htmlBlock
}
