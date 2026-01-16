package templates

import (
	"bttb/utils"
	"fmt"
	"time"
)

// AdminDigestCSVEmailData holds data specific to admin digest CSV emails
type AdminDigestCSVEmailData struct {
	UserCount    int
	CSVFilename  string
	ReportDate   string
	ReportPeriod string
	Timezone     string
	TemplateData
}

// GetAdminDigestCSVEmailTemplate returns both HTML and plain text versions of the admin digest CSV email
func GetAdminDigestCSVEmailTemplate(params AdminDigestCSVEmailData) (string, string, error) {
	params.Year = time.Now().Year()
	params.AppName = utils.GetEnv("APP_NAME", "GO-APP")

	// Get HTML version
	htmlContent, err := executeTemplate(adminDigestCSVHTMLTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute HTML template: %w", err)
	}

	// Get plain text version
	textContent, err := executeTemplate(adminDigestCSVTextTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute text template: %w", err)
	}

	return htmlContent, textContent, nil
}

const adminDigestCSVHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Daily User Report - {{.AppName}}</title>
</head>
<body style="margin: 0; padding: 0; font-family: Arial, sans-serif; background-color: #f4f4f4;">
    <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" style="min-width: 100%;">
        <tr>
            <td align="center" style="padding: 20px 0;">
                <table role="presentation" width="100%" style="max-width: 600px; margin: 0 auto; background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
                    <tr>
                        <td style="padding: 24px 30px;">
                            <h2 style="color: #2C3E50; margin: 0 0 16px 0;">Daily User Report - {{.AppName}} </h2>
                            <p style="margin: 0 0 8px 0; color: #555555;">
                                <strong>Report Date:</strong> {{.ReportDate}}
                            </p>
                            <p style="margin: 0 0 8px 0; color: #555555;">
                                <strong>Report Period:</strong> {{.ReportPeriod}}
                            </p>
                            <p style="margin: 0 0 8px 0; color: #555555;">
                                <strong>Timezone:</strong> {{.Timezone}}
                            </p>
                            <p style="margin: 0 0 16px 0; color: #555555;">
                                <strong>User Count:</strong> {{.UserCount}}
                            </p>
                            <p style="margin: 0 0 8px 0; color: #555555;">
                                CSV attached: <strong>{{.CSVFilename}}</strong>
                            </p>
                            <p style="margin: 16px 0 0 0; font-size: 12px; color: #999999;">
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

const adminDigestCSVTextTemplate = `Daily User Report - {{.AppName}}

Report Date: {{.ReportDate}}
Report Period: {{.ReportPeriod}}
Timezone: {{.Timezone}}
User Count: {{.UserCount}}
CSV: {{.CSVFilename}}

© {{.Year}} {{.AppName}}. All rights reserved.`
