package email_render

import (
	"bttb/models"
	"context"
	"encoding/json"
	"html"
	"strings"
)

const (
	TemplateKeyAIPersonalizedGreeting = "ai-personalized-greeting"
	TemplateKeyUserProgressSummary    = "user-progress-summary"
	TemplateKeyRecommendedContent     = "recommended-content"
	TemplateKeyDailyInspiration       = "daily-inspiration"
	TemplateKeyWorkoutReminder        = "workout-reminder"
	TemplateKeyMyAgents               = "my-agents"
	TemplateKeyInteractedAgents       = "interacted-agents"
	TemplateKeySurveyRecommendations  = "survey-recommendations"
)

type predefinedAIOptions struct {
	UseMemories  bool
	SystemPrompt string
}

type predefinedBlock struct {
	TemplateKey    string  `json:"templateKey"`
	AIUseMemories  *bool   `json:"aiUseMemories"`
	AISystemPrompt *string `json:"aiSystemPrompt"`
}

func predefinedAIDefaults(key string) (predefinedAIOptions, bool) {
	switch strings.TrimSpace(key) {
	case TemplateKeyAIPersonalizedGreeting:
		return predefinedAIOptions{
			UseMemories: true,
			SystemPrompt: "Write a brief, friendly, and personal greeting to the user. Do not use emojis or markdown.",
		}, true
	default:
		return predefinedAIOptions{}, false
	}
}

func renderPredefinedBlockFromJSON(ctx context.Context, raw json.RawMessage, user *models.User, mode RenderMode, rs *renderState) (string, error) {
	var b predefinedBlock
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", err
	}
	return renderPredefinedBlock(ctx, b, user, mode, rs), nil
}

func renderPredefinedBlock(ctx context.Context, b predefinedBlock, user *models.User, mode RenderMode, rs *renderState) string {
	key := strings.TrimSpace(b.TemplateKey)
	opts, ok := predefinedAIDefaults(key)
	if ok {
		if b.AIUseMemories != nil {
			opts.UseMemories = *b.AIUseMemories
		}
		if b.AISystemPrompt != nil && strings.TrimSpace(*b.AISystemPrompt) != "" {
			opts.SystemPrompt = strings.TrimSpace(*b.AISystemPrompt)
		}
	}

	return renderPredefined(ctx, key, opts, user, mode, rs)
}

func renderPredefined(ctx context.Context, key string, aiOpts predefinedAIOptions, user *models.User, mode RenderMode, rs *renderState) string {
	// Preview: always placeholder
	if mode == RenderModePreview || user == nil {
		label, desc := predefinedLabelAndDesc(key)
		return `<div style="margin:12px 0; padding:12px; border:2px dashed #cbd5e1; border-radius:10px; color:#0f172a;">` +
			`<strong>` + html.EscapeString(label) + `</strong><br/>` +
			`<span style="color:#475569;">` + html.EscapeString(desc) + `</span>` +
			`</div>`
	}

	switch key {
	case TemplateKeyAIPersonalizedGreeting:
		return renderAIGreeting(ctx, user, aiOpts, rs.disableCache)
	case TemplateKeyUserProgressSummary:
		return renderProgressSummary(ctx, user)
	case TemplateKeyMyAgents:
		return renderMyAgents(ctx, user, rs)
	case TemplateKeyInteractedAgents:
		return renderInteractedAgents(ctx, user, rs)
	case TemplateKeySurveyRecommendations:
		return renderSurveyRecommendations(ctx, user, rs)
	default:
		label, _ := predefinedLabelAndDesc(key)
		return `<div style="margin:12px 0; padding:12px; border:1px solid #e2e8f0; border-radius:10px; color:#0f172a;">` +
			html.EscapeString(label) + `</div>`
	}
}

func predefinedLabelAndDesc(key string) (label string, desc string) {
	switch key {
	case TemplateKeyAIPersonalizedGreeting:
		return "AI Personalized Greeting", "AI-generated greeting from the user's memories."
	case TemplateKeyUserProgressSummary:
		return "User Progress Summary", "Recap of recent activity and milestones."
	case TemplateKeyRecommendedContent:
		return "Recommended Content", "AI-curated content suggestions for the user."
	case TemplateKeyDailyInspiration:
		return "Daily Inspiration", "Personalized motivational message."
	case TemplateKeyWorkoutReminder:
		return "Workout Reminder", "Personalized workout suggestion."
	case TemplateKeyMyAgents:
		return "Your Agents", "List of agents the recipient owns, with magic-link buttons."
	case TemplateKeyInteractedAgents:
		return "Agents You Interacted With", "List of agents the recipient has recently interacted with, with magic-link buttons."
	case TemplateKeySurveyRecommendations:
		return "Survey Recommendations", "Personalized survey recommendation links based on the recipient's survey responses."
	default:
		return "[Unknown template]", key
	}
}

