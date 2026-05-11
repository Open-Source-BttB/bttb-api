package email_render

import (
	"bttb/utils"
	"encoding/json"
	"html"
	"log"
	"net/url"
	"strings"
)

type linkBlock struct {
	Auth           bool   `json:"auth"`
	URL            string `json:"url"`
	Label          string `json:"label"`
	RenderAsButton bool   `json:"renderAsButton"`
}

func renderLinkBlockFromJSON(raw json.RawMessage, mode RenderMode, rs *renderState) (string, error) {
	var b linkBlock
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", err
	}
	if b.Auth {
		return renderAuthLinkBlock(b, mode, rs), nil
	}
	return renderLinkBlock(b, mode, rs), nil
}

func linkBlockPrimaryColor() string {
	c := strings.TrimSpace(utils.CurrentSiteProfile().PrimaryColor)
	if c == "" {
		return "#2563eb"
	}
	return c
}

// magicRedirectPathFromURL turns a block URL into a path+query for ?redirect= (magic link).
func magicRedirectPathFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		if strings.HasPrefix(raw, "/") {
			return raw
		}
		return "/" + strings.TrimPrefix(raw, "/")
	}
	if u.Scheme != "" && u.Host != "" {
		path := u.EscapedPath()
		if path == "" {
			path = "/"
		}
		if u.RawQuery != "" {
			return path + "?" + u.RawQuery
		}
		return path
	}
	if u.Path != "" {
		out := u.EscapedPath()
		if u.RawQuery != "" {
			return out + "?" + u.RawQuery
		}
		return out
	}
	if strings.HasPrefix(raw, "/") {
		return raw
	}
	return "/" + strings.TrimPrefix(raw, "/")
}

func renderLinkBlock(b linkBlock, mode RenderMode, rs *renderState) string {
	href := strings.TrimSpace(b.URL)
	escHref, escLabel := escLinkHrefAndLabel(href, b.Label)
	return renderLinkHTML(escHref, escLabel, b.RenderAsButton)
}

func renderAuthLinkBlock(b linkBlock, mode RenderMode, rs *renderState) string {
	urlRaw := strings.TrimSpace(b.URL)
	_, escLabel := escLinkHrefAndLabel(urlRaw, b.Label)

	href := "#"
	if mode == RenderModeSend {
		if rs != nil && rs.appUrlApi != "" && rs.recipientEmailForMagicLink() != "" {
			hash, err := rs.MagicLinkHash()
			if err != nil {
				log.Printf("email_render: magic link for link block (auth=true): %v", err)
			} else {
				redir := magicRedirectPathFromURL(urlRaw)
				href = utils.GenerateMagicLinkWithRedirect(hash, rs.appUrlApi, redir)
			}
		} else {
			log.Printf("email_render: link block (auth=true) missing recipient email or APP_URL_API")
		}
	}

	escHref := html.EscapeString(strings.TrimSpace(href))
	return renderLinkHTML(escHref, escLabel, b.RenderAsButton)
}

func escLinkHrefAndLabel(hrefRaw, labelRaw string) (escHref, escLabel string) {
	href := strings.TrimSpace(hrefRaw)
	label := strings.TrimSpace(labelRaw)
	if label == "" {
		label = href
	}
	return html.EscapeString(href), html.EscapeString(label)
}

func renderLinkHTML(escHref, escLabel string, renderAsButton bool) string {
	if renderAsButton {
		return renderLinkAsButtonHTML(escHref, escLabel)
	}
	pc := html.EscapeString(linkBlockPrimaryColor())
	return `<div style="margin:12px 0;"><a href="` + escHref + `" style="color:` + pc + `; text-decoration:underline; font-weight:bold;">` + escLabel + `</a></div>`
}

// renderLinkAsButtonHTML matches templates/email.go daily auth CTA: outer td padding 20px 0,
// inner table margin 0 auto, anchor padding 15px 30px and primary fill.
func renderLinkAsButtonHTML(escHref, escLabel string) string {
	pc := html.EscapeString(linkBlockPrimaryColor())
	return `<div style="margin:12px 0;">` +
		`<table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0">` +
		`<tr><td style="padding: 20px 0;">` +
		`<table role="presentation" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto;">` +
		`<tr><td style="text-align: center;">` +
		`<a href="` + escHref + `" style="background-color: ` + pc + `; color: #ffffff; display: inline-block; padding: 15px 30px; text-decoration: none; border-radius: 5px; font-weight: bold;">` + escLabel + `</a>` +
		`</td></tr></table></td></tr></table></div>`
}
