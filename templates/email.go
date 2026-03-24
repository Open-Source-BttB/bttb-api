package templates

import (
	"bttb/utils"
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"
)

const EXPIRATION_TIME_HOURS int = 24

// TemplateData holds common data for all email templates
type TemplateData struct {
	Year                int
	AppName             string
	ExpirationTimeHours int
	PrimaryColor        string
	DailyTitle          string
	DailyHeader         string
	DailyGreetingPrefix string
	DailyIntro          string
	DailyButtonLabel    string
	DailyRecoTag        string
}

type RecommendationLink struct {
	Label string
	URL   string
}

type AgentLink struct {
	Name string
	URL  string
}

// LoginEmailData holds data specific to login emails
type LoginEmailData struct {
	Name                 string
	LoginURL             string
	UnsubscribeURL       string
	RecommendationLinks  []RecommendationLink
	MyAgentLinks         []AgentLink
	InteractedAgentLinks []AgentLink
	TemplateData
}

// GetLoginEmailTemplate returns both HTML and plain text versions of the login email
func GetLoginEmailTemplate(params LoginEmailData) (string, string, error) {
	profile := utils.CurrentSiteProfile()
	params.Year = time.Now().Year()
	params.AppName = utils.GetEnv("APP_NAME", "GO-APP")
	params.ExpirationTimeHours = EXPIRATION_TIME_HOURS
	params.PrimaryColor = profile.PrimaryColor

	// Get HTML version
	htmlContent, err := executeTemplate(loginHTMLTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute HTML template: %w", err)
	}

	// Get plain text version
	textContent, err := executeTemplate(loginTextTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute text template: %w", err)
	}

	return htmlContent, textContent, nil
}

func GetDailyAuthEmailTemplate(params LoginEmailData) (string, string, error) {
	profile := utils.CurrentSiteProfile()
	copy := utils.CurrentDailyAuthCopy()

	params.Year = time.Now().Year()
	params.AppName = utils.GetEnv("APP_NAME", "GO-APP")
	params.ExpirationTimeHours = EXPIRATION_TIME_HOURS
	params.PrimaryColor = profile.PrimaryColor
	params.DailyTitle = copy.Title
	params.DailyHeader = copy.Header
	params.DailyGreetingPrefix = copy.GreetingPrefix
	params.DailyIntro = copy.Intro
	params.DailyButtonLabel = copy.ButtonLabel
	params.DailyRecoTag = copy.RecommendationsTag

	params.DailyTitle = fillWithAppName(params.DailyTitle, params.AppName)
	params.DailyHeader = fillWithAppName(params.DailyHeader, params.AppName)
	params.DailyIntro = fillWithAppName(params.DailyIntro, params.AppName)
	params.DailyButtonLabel = fillWithAppName(params.DailyButtonLabel, params.AppName)

	// Get HTML version
	htmlContent, err := executeTemplate(dailyAuthHTMLTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute HTML template: %w", err)
	}

	// Get plain text version
	textContent, err := executeTemplate(dailyAuthTextTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute text template: %w", err)
	}

	return htmlContent, textContent, nil
}

func executeTemplate(tmpl string, data interface{}) (string, error) {
	t, err := template.New("email").Parse(tmpl)
	if err != nil {
		return "", fmt.Errorf("failed to parse template: %w", err)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute template: %w", err)
	}

	return buf.String(), nil
}

func fillWithAppName(templateValue, appName string) string {
	if strings.Contains(templateValue, "%s") {
		return fmt.Sprintf(templateValue, appName)
	}
	return templateValue
}

// loginHTMLTemplate is the HTML template for login emails
const loginHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Login to {{.AppName}}</title>
</head>
<body style="margin: 0; padding: 0; font-family: Arial, sans-serif; background-color: #f4f4f4;">
    <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" style="min-width: 100%;">
        <tr>
            <td align="center" style="padding: 20px 0;">
                <!-- Main content table with max-width -->
                <table role="presentation" width="100%" style="max-width: 600px; margin: 0 auto; background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
                    <tr>
                        <td style="padding: 20px 0; text-align: center; background-color: #ffffff; border-top-left-radius: 8px; border-top-right-radius: 8px;">
                            <h1 style="color: #2C3E50; margin: 0;">{{.AppName}}</h1>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 40px 30px; background-color: #ffffff;">
                            <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0">
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 16px; line-height: 24px; color: #555555;">
                                            Hello{{ .Name}},
                                        </p>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 16px; line-height: 24px; color: #555555;">
                                            You recently requested to log in to your {{.AppName}} account. Click the button below to securely sign in:
                                        </p>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <table role="presentation" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto;">
                                            <tr>
                                                <td style="text-align: center;">
                                                    <a href="{{.LoginURL}}" style="background-color: {{.PrimaryColor}}; color: #ffffff; display: inline-block; padding: 15px 30px; text-decoration: none; border-radius: 5px; font-weight: bold;">Sign In to {{.AppName}}</a>
                                                </td>
                                            </tr>
                                        </table>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 14px; line-height: 24px; color: #555555;">
                                            This login link will expire in {{.ExpirationTimeHours}} hours. If you didn't request this login, please ignore this email.
                                        </p>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 20px; text-align: center; background-color: #f8f9fa; border-bottom-left-radius: 8px; border-bottom-right-radius: 8px;">
                            <p style="margin: 0; font-size: 12px; line-height: 20px; color: #999999;">
                                &copy; {{.Year}} {{.AppName}}. All rights reserved.<br>
                                This is an automated message, please do not reply to this email.
                            </p>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`

// loginTextTemplate is the plain text template for login emails
const loginTextTemplate = `Hello {{.Name}},

You recently requested to log in to your {{.AppName}} account. Click the link below to securely sign in:

{{.LoginURL}}

This login link will expire in {{.ExpirationTimeHours}} hours. If you didn't request this login, please ignore this email.

© {{.Year}} {{.AppName}}. All rights reserved.
This is an automated message, please do not reply to this email.`

const dailyAuthHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{.DailyTitle}}</title>
</head>
<body style="margin: 0; padding: 0; font-family: Arial, sans-serif; background-color: #f4f4f4;">
    <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" style="min-width: 100%;">
        <tr>
            <td align="center" style="padding: 20px 0;">
                <!-- Main content table with max-width -->
                <table role="presentation" width="100%" style="max-width: 600px; margin: 0 auto; background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
                    <tr>
                        <td style="padding: 20px 0; text-align: center; background-color: #ffffff; border-top-left-radius: 8px; border-top-right-radius: 8px;">
                            <h2 style="color: #000000; margin: 0;">{{.DailyHeader}}</h2>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 40px 30px; background-color: #ffffff;">
                            <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0">
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 16px; line-height: 24px; color: #000000;">
                                            {{.DailyGreetingPrefix}} {{.Name}},
                                        </p>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 16px; line-height: 24px; color: #000000;">
                                            {{.DailyIntro}}
                                        </p>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <table role="presentation" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto;">
                                            <tr>
                                                <td style="text-align: center;">
                                                    <a href="{{.LoginURL}}" style="background-color: {{.PrimaryColor}}; color: #ffffff; display: inline-block; padding: 15px 30px; text-decoration: none; border-radius: 5px; font-weight: bold;">{{.DailyButtonLabel}}</a>
                                                </td>
                                            </tr>
                                        </table>
                                    </td>
                                </tr>
                                {{if .MyAgentLinks}}
                                <tr>
                                    <td style="padding: 0 0 20px 0; text-align: left;">
                                        <p style="margin: 0 0 10px 0; font-size: 16px; line-height: 24px; color: #000000; font-weight: bold;">
                                            Your Agents
                                        </p>
                                        {{range .MyAgentLinks}}
                                        <div style="margin: 8px 0 0 0;">
                                            <a href="{{.URL}}" style="color: {{$.PrimaryColor}}; text-decoration: underline; font-weight: bold;">{{.Name}}</a>
                                        </div>
                                        {{end}}
                                    </td>
                                </tr>
                                {{end}}
                                {{if .InteractedAgentLinks}}
                                <tr>
                                    <td style="padding: 0 0 20px 0; text-align: left;">
                                        <p style="margin: 0 0 10px 0; font-size: 16px; line-height: 24px; color: #000000; font-weight: bold;">
                                            Agents You Interacted With
                                        </p>
                                        {{range .InteractedAgentLinks}}
                                        <div style="margin: 8px 0 0 0;">
                                            <a href="{{.URL}}" style="color: {{$.PrimaryColor}}; text-decoration: underline; font-weight: bold;">{{.Name}}</a>
                                        </div>
                                        {{end}}
                                    </td>
                                </tr>
                                {{end}}
                                {{if .RecommendationLinks}}
                                <tr>
                                    <td style="padding: 0 0 20px 0; text-align: left;">
                                        <p style="margin: 0 0 10px 0; font-size: 16px; line-height: 24px; color: #000000;">
                                            Click {{if eq (len .RecommendationLinks) 1}}the link{{else}}the links{{end}} below to view recommendations {{.DailyRecoTag}}.
                                        </p>
                                        {{range .RecommendationLinks}}
                                        <div style="margin: 8px 0 0 0;">
                                            <a href="{{.URL}}" style="color: {{$.PrimaryColor}}; text-decoration: underline; font-weight: bold;">{{.Label}}</a>
                                        </div>
                                        {{end}}
                                    </td>
                                </tr>
                                {{end}}
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 14px; line-height: 24px; color: #000000;">
                                            This login link will expire in {{.ExpirationTimeHours}} hours. Pease do not share, this sign-in is personal to you.
                                        </p>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 20px; text-align: center; background-color: #f8f9fa; border-bottom-left-radius: 8px; border-bottom-right-radius: 8px;">
                            <p style="margin: 0 0 12px 0; font-size: 12px; line-height: 20px; color: #999999;">
                                If you no longer want daily or occasional emails, you can unsubscribe:
                                <a href="{{.UnsubscribeURL}}" style="color: {{.PrimaryColor}}; text-decoration: underline;">Unsubscribe</a>
                            </p>
                            <p style="margin: 0; font-size: 12px; line-height: 20px; color: #999999;">
                                &copy; {{.Year}} {{.AppName}}. All rights reserved.<br>
                            </p>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`

const dailyAuthTextTemplate = `{{.DailyGreetingPrefix}} {{.Name}},

{{.DailyIntro}}

{{.LoginURL}}
{{if .MyAgentLinks}}

Your Agents:
{{range .MyAgentLinks}}
- {{.Name}}: {{.URL}}
{{end}}
{{end}}
{{if .InteractedAgentLinks}}

Agents You Interacted With:
{{range .InteractedAgentLinks}}
- {{.Name}}: {{.URL}}
{{end}}
{{end}}
{{if .RecommendationLinks}}

{{if eq (len .RecommendationLinks) 1}}Click link below to view recommendations:{{else}}Click links below to view recommendations:{{end}}
{{range .RecommendationLinks}}
- {{.Label}}: {{.URL}}
{{end}}
{{end}}

This login link will expire in {{.ExpirationTimeHours}} hours. Pease do not share, this sign-in is personal to you.

Unsubscribe from daily or occasional emails: {{.UnsubscribeURL}}

© {{.Year}} {{.AppName}}. All rights reserved.`
