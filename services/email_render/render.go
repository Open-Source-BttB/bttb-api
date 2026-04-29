package email_render

import (
	"bttb/models"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"
)

type RenderMode string

const (
	RenderModePreview RenderMode = "preview"
	RenderModeSend    RenderMode = "send"
)

// RenderPreview renders a stateless preview for the editor. Predefined blocks are placeholders.
func RenderPreview(payload models.EmailItemPayload) (string, error) {
	// Create a minimal EmailItem shim for rendering.
	email := &models.EmailItem{
		ID:           "",
		Name:         payload.Name,
		Description:  payload.Description,
		Subject:      payload.Subject,
		Recipients:   payload.Recipients,
		Blocks:       payload.Blocks,
		Schedule:     payload.Schedule,
		IsDailyEmail: payload.IsDailyEmail,
		Status:       models.DeriveEmailStatus(payload.IsDailyEmail, payload.Schedule),
	}
	return renderEmail(context.Background(), email, nil, RenderModePreview)
}

// RenderForUser renders an email for a concrete user (send-test and send pipeline).
func RenderForUser(ctx context.Context, email *models.EmailItem, user *models.User) (string, error) {
	return renderEmail(ctx, email, user, RenderModeSend)
}

func renderEmail(ctx context.Context, email *models.EmailItem, user *models.User, mode RenderMode) (string, error) {
	var blocksHTML strings.Builder
	for i, raw := range email.Blocks {
		htmlBlock, err := renderBlock(ctx, raw, user, mode)
		if err != nil {
			// Skip broken block but keep the email renderable.
			blocksHTML.WriteString(fmt.Sprintf(`<div style="color:#a00;">[Block %d failed to render]</div>`, i))
			continue
		}
		blocksHTML.WriteString(htmlBlock)
	}

	data := struct {
		Subject string
		Body    template.HTML
	}{
		Subject: html.EscapeString(strings.TrimSpace(email.Subject)),
		Body:    template.HTML(blocksHTML.String()),
	}

	tpl, err := template.New("email").Parse(shellTemplate)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func renderBlock(ctx context.Context, raw json.RawMessage, user *models.User, mode RenderMode) (string, error) {
	var meta struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return "", err
	}

	switch meta.Type {
	case "text":
		var b struct {
			Content string `json:"content"`
		}
		_ = json.Unmarshal(raw, &b)
		return `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">` + nl2br(html.EscapeString(b.Content)) + `</div>`, nil

	case "link":
		var b struct {
			URL   string `json:"url"`
			Label string `json:"label"`
		}
		_ = json.Unmarshal(raw, &b)
		u := html.EscapeString(strings.TrimSpace(b.URL))
		label := html.EscapeString(strings.TrimSpace(b.Label))
		if label == "" {
			label = u
		}
		return `<div style="margin:12px 0;"><a href="` + u + `" style="color:#2563eb; text-decoration:underline;">` + label + `</a></div>`, nil

	case "image":
		var b struct {
			Src     string  `json:"src"`
			Alt     *string `json:"alt"`
			LinkURL *string `json:"linkUrl"`
		}
		_ = json.Unmarshal(raw, &b)
		src := html.EscapeString(strings.TrimSpace(b.Src))
		alt := ""
		if b.Alt != nil {
			alt = html.EscapeString(*b.Alt)
		}
		img := `<img src="` + src + `" alt="` + alt + `" style="max-width:100%; border-radius:10px; display:block;" />`
		if b.LinkURL != nil && strings.TrimSpace(*b.LinkURL) != "" {
			link := html.EscapeString(strings.TrimSpace(*b.LinkURL))
			img = `<a href="` + link + `" style="display:block;">` + img + `</a>`
		}
		return `<div style="margin:12px 0;">` + img + `</div>`, nil

	case "predefined":
		var b struct {
			TemplateKey string `json:"templateKey"`
		}
		_ = json.Unmarshal(raw, &b)
		return renderPredefined(ctx, strings.TrimSpace(b.TemplateKey), user, mode), nil
	default:
		return "", fmt.Errorf("unknown block type: %s", meta.Type)
	}
}

func renderPredefined(ctx context.Context, key string, user *models.User, mode RenderMode) string {
	// Preview: always placeholder
	if mode == RenderModePreview || user == nil {
		label, desc := predefinedLabelAndDesc(key)
		return `<div style="margin:12px 0; padding:12px; border:2px dashed #cbd5e1; border-radius:10px; color:#0f172a;">` +
			`<strong>` + html.EscapeString(label) + `</strong><br/>` +
			`<span style="color:#475569;">` + html.EscapeString(desc) + `</span>` +
			`</div>`
	}

	switch key {
	case "ai-personalized-greeting":
		return renderAIGreeting(ctx, user)
	case "user-progress-summary":
		return renderProgressSummary(ctx, user)
	default:
		label, _ := predefinedLabelAndDesc(key)
		return `<div style="margin:12px 0; padding:12px; border:1px solid #e2e8f0; border-radius:10px; color:#0f172a;">` +
			html.EscapeString(label) + `</div>`
	}
}

func predefinedLabelAndDesc(key string) (label string, desc string) {
	switch key {
	case "ai-personalized-greeting":
		return "AI Personalized Greeting", "AI-generated greeting from the user's memories."
	case "user-progress-summary":
		return "User Progress Summary", "Recap of recent activity and milestones."
	case "recommended-content":
		return "Recommended Content", "AI-curated content suggestions for the user."
	case "daily-inspiration":
		return "Daily Inspiration", "Personalized motivational message."
	case "workout-reminder":
		return "Workout Reminder", "Personalized workout suggestion."
	default:
		return "[Unknown template]", key
	}
}

func nl2br(s string) string {
	return strings.ReplaceAll(s, "\n", "<br/>")
}

var tagRegex = regexp.MustCompile(`<[^>]+>`)

// StripToText creates a naive plain-text fallback from HTML.
func StripToText(htmlStr string) string {
	s := tagRegex.ReplaceAllString(htmlStr, " ")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}

const shellTemplate = `<!DOCTYPE html>
<html>
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>{{.Subject}}</title>
  </head>
  <body style="margin:0; padding:0; font-family: Arial, Helvetica, sans-serif; background:#f8fafc;">
    <div style="max-width:640px; margin:0 auto; padding:24px;">
      <div style="background:#ffffff; border:1px solid #e2e8f0; border-radius:14px; padding:24px;">
        {{.Body}}
        <hr style="border:none; border-top:1px solid #e2e8f0; margin:24px 0;" />
        <div style="font-size:12px; color:#64748b;">
          You are receiving this email because you have an account with the app.
        </div>
      </div>
    </div>
  </body>
</html>`
