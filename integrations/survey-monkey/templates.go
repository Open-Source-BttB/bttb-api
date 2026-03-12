package surveymonkey

import (
	"bytes"
	"fmt"
	"html/template"
	"time"

	"bttb/utils"
)

type NewUserEmailData struct {
	Email               string
	RecommendationLinks []RecommendationLink
	UnsubscribeURL      string
	Year                int
	AppName             string
	PrimaryColor        string
}

type RecommendationLink struct {
	Label string
	URL   string
}

func GetNewUserEmailTemplate(params NewUserEmailData) (string, string, error) {
	params.Year = time.Now().Year()
	if params.AppName == "" {
		params.AppName = utils.GetEnv("APP_NAME", "GO-APP")
	}
	if params.PrimaryColor == "" {
		params.PrimaryColor = utils.CurrentSiteProfile().PrimaryColor
	}

	htmlContent, err := executeTemplate(newUserHTMLTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute HTML template: %w", err)
	}
	textContent, err := executeTemplate(newUserTextTemplate, params)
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

const newUserHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Start Your Survey Results Analysis</title>
</head>
<body style="margin: 0; padding: 0; font-family: Arial, sans-serif; background-color: #f4f4f4;">
    <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" style="min-width: 100%;">
        <tr>
            <td align="center" style="padding: 20px 0;">
                <table role="presentation" width="100%" style="max-width: 600px; margin: 0 auto; background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
                    <tr>
                        <td style="padding: 20px 0; text-align: center; background-color: #ffffff; border-top-left-radius: 8px; border-top-right-radius: 8px;">
                            <h2 style="color: #000000; margin: 0;">Start Your Survey Results Analysis</h2>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 40px 30px; background-color: #ffffff; text-align: left;">
                            <p style="margin: 0 0 16px 0; font-size: 16px; line-height: 24px; color: #000000;">
                                Hi,
                            </p>
                            {{if .RecommendationLinks}}
                            <p style="margin: 0 0 16px 0; font-size: 16px; line-height: 24px; color: #000000; text-align: left;">
                                Click {{if eq (len .RecommendationLinks) 1}}the link{{else}}the links{{end}} below to view your personalized recommendations from the Christian Analyst.
                            </p>
                            <div style="text-align: left; margin: 8px 0 0 0;">
                                {{range .RecommendationLinks}}
                                <div style="margin: 16px 0 0 0;">
                                    <a href="{{.URL}}" style="color: {{$.PrimaryColor}}; text-decoration: underline; font-weight: bold;">
                                        {{.Label}}
                                    </a>
                                </div>
                                {{end}}
                            </div>
                            {{else}}
                            <p style="margin: 0 0 16px 0; font-size: 16px; line-height: 24px; color: #000000; text-align: left;">
                                View your survey-based recommendations from the Christian Analyst.
                            </p>
                            {{end}}
                            <p style="margin: 16px 0 0 0; font-size: 14px; line-height: 24px; color: #000000;">
                                {{if eq (len .RecommendationLinks) 1}}This link{{else}}These links{{end}} will expire in 24 hours. Please do not share, {{if eq (len .RecommendationLinks) 1}}link is{{else}}each link is{{end}} personal to you.
                            </p>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 20px; text-align: center; background-color: #f8f9fa; border-bottom-left-radius: 8px; border-bottom-right-radius: 8px;">
                            <p style="margin: 0 0 12px 0; font-size: 12px; line-height: 20px; color: #999999;">
                                If you no longer want emails, you can unsubscribe:
                                <a href="{{.UnsubscribeURL}}" style="color: {{.PrimaryColor}}; text-decoration: underline;">Unsubscribe</a>
                            </p>
                            <p style="margin: 0; font-size: 12px; line-height: 20px; color: #999999;">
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

const newUserTextTemplate = `Start Your Survey Results Analysis

Hi,

{{if .RecommendationLinks}}{{if eq (len .RecommendationLinks) 1}}Click link below to view recommendations from the Christian Analyst based on the survey data we have.{{else}}Click links below to view recommendations from the Christian Analyst based on the survey data we have.{{end}}

{{range .RecommendationLinks}}
- {{.Label}}: {{.URL}}
{{end}}
{{else}}View your survey-based recommendations from the Christian Analyst.{{end}}

This login link will expire in 24 hours. Pease do not share, this sign-in is personal to you.

Unsubscribe from emails: {{.UnsubscribeURL}}

© {{.Year}} {{.AppName}}. All rights reserved.`
