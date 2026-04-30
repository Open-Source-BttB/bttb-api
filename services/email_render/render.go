package email_render

import (
	"bttb/models"
	"bttb/utils"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"log"
	"regexp"
	"strings"
	"time"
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
	return renderEmail(context.Background(), email, nil, "", RenderModePreview)
}

// RenderForUser renders an email for a concrete user (send-test and send pipeline).
// recipientEmail is used to generate a per-recipient unsubscribe link (category: notification).
// It may differ from user.Email (e.g. manual recipients without a user account); pass an empty
// string only when no recipient is known (the unsubscribe link will be omitted).
func RenderForUser(ctx context.Context, email *models.EmailItem, user *models.User, recipientEmail string) (string, error) {
	return renderEmail(ctx, email, user, recipientEmail, RenderModeSend)
}

func renderEmail(ctx context.Context, email *models.EmailItem, user *models.User, recipientEmail string, mode RenderMode) (string, error) {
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

	profile := utils.CurrentSiteProfile()
	appName := strings.TrimSpace(utils.GetEnv("APP_NAME", ""))
	if appName == "" {
		appName = "GO-APP"
	}

	data := struct {
		Subject        string
		Body           template.HTML
		UnsubscribeURL string
		HasUnsubscribe bool
		PrimaryColor   string
		AppName        string
		Year           int
	}{
		Subject:      html.EscapeString(strings.TrimSpace(email.Subject)),
		Body:         template.HTML(blocksHTML.String()),
		PrimaryColor: profile.PrimaryColor,
		AppName:      appName,
		Year:         time.Now().Year(),
	}

	if mode == RenderModeSend {
		if link := buildUnsubscribeLink(recipientEmail); link != "" {
			data.UnsubscribeURL = link
			data.HasUnsubscribe = true
		}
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

// buildUnsubscribeLink generates a category=notification unsubscribe link for the recipient.
// Returns an empty string when prerequisites are missing (no email, no APP_URL_API, or token gen fails)
// so that rendering never fails because of unsubscribe link issues.
func buildUnsubscribeLink(recipientEmail string) string {
	addr := strings.ToLower(strings.TrimSpace(recipientEmail))
	if addr == "" {
		return ""
	}
	appURL := strings.TrimSpace(utils.GetEnv("APP_URL_API", ""))
	if appURL == "" {
		return ""
	}
	token, err := utils.GenerateUnsubscribeToken(addr, models.EmailCategoryNotification)
	if err != nil {
		log.Printf("email_render: failed to generate unsubscribe token for %s: %v", addr, err)
		return ""
	}
	return utils.GenerateUnsubscribeLink(token, appURL)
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
  <body style="margin:0; padding:0; font-family: Arial, Helvetica, sans-serif; background:#f4f6fa; color:#000000;">
    <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#f4f6fa;">
      <tr>
        <td align="center" style="padding:24px 12px;">
          <table role="presentation" width="640" cellpadding="0" cellspacing="0" border="0" style="max-width:640px; width:100%; background:#ffffff; border:1px solid #e2e8f0; border-radius:8px; box-shadow:0 1px 2px rgba(15,23,42,0.04);">
            <tr>
              <td style="padding:28px 28px 8px 28px; font-size:14px; line-height:1.55; color:#0f172a;">
                {{.Body}}
              </td>
            </tr>
            <tr>
              <td style="padding:20px 28px; text-align:center; background-color:#f8f9fa; border-top:1px solid #e2e8f0; border-bottom-left-radius:8px; border-bottom-right-radius:8px;">
                {{if .HasUnsubscribe}}
                <p style="margin:0 0 12px 0; font-size:12px; line-height:20px; color:#999999;">
                  If you no longer want these emails, you can unsubscribe:
                  <a href="{{.UnsubscribeURL}}" style="color:{{.PrimaryColor}}; text-decoration:underline;">Unsubscribe</a>
                </p>
                {{end}}
                <p style="margin:0; font-size:12px; line-height:20px; color:#999999;">
                  &copy; {{.Year}} {{.AppName}}. All rights reserved.
                </p>
              </td>
            </tr>
          </table>
        </td>
      </tr>
    </table>
  </body>
</html>`
