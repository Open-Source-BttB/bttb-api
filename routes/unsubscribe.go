package routes

import (
	"bttb/models"
	"bttb/utils"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type unsubscribePageData struct {
	Title                string
	Message              string
	Detail               string
	Token                string
	ButtonLabel          string
	ShowForm             bool
	CategoryName         string
	Email                string
	AppName              string
	AppURL               string
	LogoURL              string
	PrimaryColor         string
	LogoMaxHeight        string
	ShowAppLinkInMessage bool
}

const unsubscribeHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>{{.Title}}</title>
</head>
<body style="margin:0;padding:0;font-family:Arial,sans-serif;background-color:#f4f4f4;">
  <table role="presentation" width="100%" cellspacing="0" cellpadding="0">
    <tr>
      <td align="center" style="padding:24px 0;">
        <table role="presentation" width="100%" style="max-width:600px;background:#ffffff;border-radius:8px;padding:24px;">
          <tr>
            <td style="text-align:center;">
              {{if .AppURL}}
                {{if .LogoURL}}
                  <a href="{{.AppURL}}" style="display:inline-block;margin-bottom:12px;">
                    <img src="{{.LogoURL}}" alt="{{.AppName}}" style="max-height:{{.LogoMaxHeight}};max-width:160px;">
                  </a>
                {{else}}
                  <a href="{{.AppURL}}" style="display:inline-block; margin-bottom:12px; text-decoration:none; font-size:24px; font-weight:bold; color:{{.PrimaryColor}};">
                    {{.AppName}}
                  </a>
                {{end}}
              {{end}}
              <h1 style="margin:12px 0 12px 0;color:#2C3E50;">{{.Title}}</h1>
              <p style="margin:0 0 12px 0;color:#555555;font-size:16px;line-height:24px;">
                {{.Message}}
              </p>
              {{if .Detail}}
              <p style="margin:0 0 16px 0;color:#777777;font-size:14px;line-height:22px;">{{.Detail}}</p>
              {{end}}
              {{if .Email}}
              <p style="margin:0 0 16px 0;color:#555555;font-size:14px;line-height:22px;">
                <strong>{{.Email}}</strong>
              </p>
              {{end}}
              {{if .ShowForm}}
              <form method="POST" action="/unsubscribe">
                <input type="hidden" name="token" value="{{.Token}}">
                <button type="submit" style="background-color:{{.PrimaryColor}};color:#ffffff;border:none;padding:12px 20px;border-radius:5px;font-weight:bold;cursor:pointer;">
                  {{.ButtonLabel}}
                </button>
              </form>
              {{end}}
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`

func unsubscribeCategoryLabel(category string) string {
	switch category {
	case models.EmailCategoryNotification:
		return "daily and occasional"
	default:
		return category
	}
}

func renderUnsubscribePage(c *gin.Context, statusCode int, data unsubscribePageData) {
	if data.AppName == "" {
		data.AppName = utils.GetEnv("APP_NAME", "App")
	}
	if data.AppURL == "" {
		data.AppURL = utils.GetEnv("APP_URL_WEB", "")
	}
	if data.LogoURL == "" {
		data.LogoURL = utils.GetEnv("APP_LOGO_URL", "")
	}
	profile := utils.CurrentSiteProfile()
	if data.PrimaryColor == "" {
		data.PrimaryColor = profile.PrimaryColor
	}
	if data.LogoMaxHeight == "" {
		data.LogoMaxHeight = profile.UnsubscribeLogoMaxHeight
	}
	tmpl, err := template.New("unsubscribe").Parse(unsubscribeHTMLTemplate)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to render unsubscribe page")
		return
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		c.String(http.StatusInternalServerError, "Failed to render unsubscribe page")
		return
	}

	c.Data(statusCode, "text/html; charset=utf-8", []byte(buf.String()))
}

func unsubscribeGetHandler(c *gin.Context) {
	token := c.Query("token")
	if token == "" {
		renderUnsubscribePage(c, http.StatusBadRequest, unsubscribePageData{
			Title:   "Invalid link",
			Message: "This unsubscribe link is missing information.",
			Detail:  "Please use the link from the most recent email you received.",
		})
		return
	}

	payload, err := utils.VerifyUnsubscribeToken(token)
	if err != nil {
		message := "This unsubscribe link is invalid."
		if err == utils.ErrUnsubscribeTokenExpired {
			message = "This unsubscribe link has expired."
		}
		renderUnsubscribePage(c, http.StatusBadRequest, unsubscribePageData{
			Title:   "Link expired",
			Message: message,
			Detail:  "Please use the link from the most recent email you received.",
		})
		return
	}

	categoryLabel := unsubscribeCategoryLabel(payload.Category)
	renderUnsubscribePage(c, http.StatusOK, unsubscribePageData{
		Title:                "Confirm unsubscribe",
		Message:              fmt.Sprintf("You are about to unsubscribe from %s emails.", categoryLabel),
		Detail:               "After confirming, you will no longer receive these emails.",
		Token:                token,
		ButtonLabel:          "Unsubscribe",
		ShowForm:             true,
		ShowAppLinkInMessage: true,
		Email:                payload.Email,
	})
}

func unsubscribePostHandler(c *gin.Context) {
	token := c.PostForm("token")
	if token == "" {
		renderUnsubscribePage(c, http.StatusBadRequest, unsubscribePageData{
			Title:   "Invalid request",
			Message: "This unsubscribe request is missing information.",
			Detail:  "Please use the link from your email again.",
		})
		return
	}

	payload, err := utils.VerifyUnsubscribeToken(token)
	if err != nil {
		message := "This unsubscribe link is invalid."
		if err == utils.ErrUnsubscribeTokenExpired {
			message = "This unsubscribe link has expired."
		}
		renderUnsubscribePage(c, http.StatusBadRequest, unsubscribePageData{
			Title:   "Link expired",
			Message: message,
			Detail:  "Please use the link from the most recent email you received.",
		})
		return
	}

	user, err := models.GetUserByEmail(payload.Email)
	if err != nil {
		if err == sql.ErrNoRows {
			renderUnsubscribePage(c, http.StatusOK, unsubscribePageData{
				Title:   "Unsubscribe complete",
				Message: "You have been unsubscribed from these emails.",
				Detail:  "If you still receive messages, contact support.",
			})
			return
		}
		renderUnsubscribePage(c, http.StatusInternalServerError, unsubscribePageData{
			Title:   "Server error",
			Message: "We could not process your request.",
			Detail:  "Please try again later.",
		})
		return
	}

	// Unsubscribe link was used → treat as confirmed email (they control the inbox)
	if user.ConfirmedAt == nil {
		_ = models.MarkUserConfirmed(user.ID)
	}

	if err := models.AddUserUnsubscribeCategory(user.ID, payload.Category); err != nil {
		renderUnsubscribePage(c, http.StatusInternalServerError, unsubscribePageData{
			Title:   "Server error",
			Message: "We could not update your email preferences.",
			Detail:  "Please try again later.",
		})
		return
	}

	categoryLabel := unsubscribeCategoryLabel(payload.Category)
	renderUnsubscribePage(c, http.StatusOK, unsubscribePageData{
		Title:                "Unsubscribe complete",
		Message:              fmt.Sprintf("You have been unsubscribed from %s emails.", categoryLabel),
		Detail:               "You can resubscribe at any time in your account settings.",
		Email:                payload.Email,
		ShowAppLinkInMessage: true,
	})
}
