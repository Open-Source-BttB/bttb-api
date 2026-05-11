package email_render

import (
	"bttb/models"
	"encoding/json"
	"html"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

type textBlock struct {
	Content string `json:"content"`
}

var textHTMLPolicy = bluemonday.UGCPolicy()

func sanitizeTextBlockHTML(raw string) string {
	// Preserve line breaks while still allowing safe HTML tags like <h1>.
	// Convert newlines to <br/> before sanitizing so formatting survives.
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	withBreaks := strings.ReplaceAll(raw, "\n", "<br/>")
	return textHTMLPolicy.Sanitize(withBreaks)
}

func renderTextBlockFromJSON(raw json.RawMessage, user *models.User, mode RenderMode, rs *renderState) (string, error) {
	var b textBlock
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", err
	}
	return renderTextBlock(b, user, mode, rs), nil
}

func applyEmailMacros(raw string, user *models.User, rs *renderState, mode RenderMode) string {
	// Keep macro values safe: they will be injected into HTML content, so escape first.
	username := ""
	first := ""
	last := ""
	if mode == RenderModePreview {
		username = "[USERNAME]"
		first = "[FIRST NAME]"
		last = "[LAST NAME]"
	} else if user != nil {
		first = strings.TrimSpace(user.FirstName)
		last = strings.TrimSpace(user.LastName)
		if first != "" && last != "" {
			username = first + " " + last
		} else if first != "" {
			username = first
		} else if last != "" {
			username = last
		} else if strings.TrimSpace(user.Email) != "" {
			username = strings.TrimSpace(user.Email)
		}
	} else if rs != nil {
		username = strings.TrimSpace(rs.recipientEmailForMagicLink())
	}
	// Escape to avoid turning user data into HTML.
	username = html.EscapeString(username)
	first = html.EscapeString(first)
	last = html.EscapeString(last)

	repl := strings.NewReplacer(
		"{{username}}", username,
		"{{first_name}}", first,
		"{{last_name}}", last,
	)
	return repl.Replace(raw)
}

func renderTextBlock(b textBlock, user *models.User, mode RenderMode, rs *renderState) string {
	withMacros := applyEmailMacros(b.Content, user, rs, mode)
	return `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">` + sanitizeTextBlockHTML(withMacros) + `</div>`
}

