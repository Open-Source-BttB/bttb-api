package email_render

import (
	"bttb/utils"
	"encoding/json"
	"html"
	"log"
	"strings"
)

type imageBlock struct {
	Src     string  `json:"src"`
	Alt     *string `json:"alt"`
	LinkURL *string `json:"linkUrl"`
	Auth    bool    `json:"auth"`
}

func renderImageBlockFromJSON(raw json.RawMessage, mode RenderMode, rs *renderState) (string, error) {
	var b imageBlock
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", err
	}
	return renderImageBlock(b, mode, rs), nil
}

func renderImageBlock(b imageBlock, mode RenderMode, rs *renderState) string {
	src := html.EscapeString(strings.TrimSpace(b.Src))
	alt := ""
	if b.Alt != nil {
		alt = html.EscapeString(*b.Alt)
	}
	img := `<img src="` + src + `" alt="` + alt + `" style="max-width:100%; border-radius:10px; display:block;" />`
	if b.LinkURL != nil && strings.TrimSpace(*b.LinkURL) != "" {
		linkRaw := strings.TrimSpace(*b.LinkURL)
		href := linkRaw
		if b.Auth {
			href = "#"
			if mode == RenderModeSend {
				if rs != nil && rs.appUrlApi != "" && rs.recipientEmailForMagicLink() != "" {
					hash, err := rs.MagicLinkHash()
					if err != nil {
						log.Printf("email_render: magic link for image block (auth=true): %v", err)
					} else {
						redir := magicRedirectPathFromURL(linkRaw)
						href = utils.GenerateMagicLinkWithRedirect(hash, rs.appUrlApi, redir)
					}
				} else {
					log.Printf("email_render: image block (auth=true) missing recipient email or APP_URL_API")
				}
			}
		}
		link := html.EscapeString(strings.TrimSpace(href))
		img = `<a href="` + link + `" style="display:block;">` + img + `</a>`
	}
	return `<div style="margin:12px 0;">` + img + `</div>`
}
