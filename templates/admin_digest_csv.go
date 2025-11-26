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
                <!-- Main content table with max-width -->
                <table role="presentation" width="100%" style="max-width: 600px; margin: 0 auto; background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
                    <tr>
                        <td style="padding: 20px 0; text-align: center; background-color: #ffffff; border-top-left-radius: 8px; border-top-right-radius: 8px;">
                            <h1 style="color: #2C3E50; margin: 0;">{{.AppName}} Daily User Report</h1>
                        </td>
                    </tr>
                    <tr>
                        <td style="padding: 40px 30px; background-color: #ffffff;">
                            <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0">
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 16px; line-height: 24px; color: #555555;">
                                            Hello Admin,
                                        </p>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 0 0 20px 0;">
                                        <p style="margin: 0; font-size: 16px; line-height: 24px; color: #555555;">
                                            Here's your daily user registration report for <strong>{{.ReportDate}}</strong>.
                                        </p>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <div style="background-color: #f8f9fa; padding: 20px; border-radius: 5px; margin: 20px 0;">
                                            <h2 style="margin: 0 0 15px 0; color: #2C3E50;">Report Summary</h2>
                                            <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0">
                                                <tr>
                                                    <td style="padding: 5px 0; font-weight: bold; color: #2C3E50;">Period:</td>
                                                    <td style="padding: 5px 0; color: #555555;">{{.ReportPeriod}}</td>
                                                </tr>
                                                <tr>
                                                    <td style="padding: 5px 0; font-weight: bold; color: #2C3E50;">New Users:</td>
                                                    <td style="padding: 5px 0; color: #555555; font-weight: bold;">{{.UserCount}}</td>
                                                </tr>
                                            </table>
                                        </div>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <div style="background-color: #e3f2fd; padding: 20px; border-radius: 5px; border-left: 4px solid #2196F3;">
                                            <h3 style="margin: 0 0 10px 0; color: #1976D2;">📎 CSV Attachment</h3>
                                            <p style="margin: 0; font-size: 14px; line-height: 20px; color: #555555;">
                                                A CSV file named <strong>"{{.CSVFilename}}"</strong> has been attached to this email containing detailed information about all new user registrations.
                                            </p>
                                            <p style="margin: 10px 0 0 0; font-size: 13px; line-height: 18px; color: #777777;">
                                                You can open this file in Excel, Google Sheets, or any spreadsheet application to analyze the data.
                                            </p>
                                        </div>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <p style="margin: 0; font-size: 14px; line-height: 20px; color: #777777;">
                                            This report is generated automatically every day. If you have any questions about the data or need additional reports, please contact the development team.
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
                                This is an automated daily report. Please do not reply to this email.
                            </p>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>
</body>
</html>`

const adminDigestCSVTextTemplate = `{{.AppName}} Daily User Report

Hello Admin,

Here's your daily user registration report for {{.ReportDate}}.

REPORT SUMMARY
---------------
Period: {{.ReportPeriod}}
New Users: {{.UserCount}}

CSV ATTACHMENT
---------------
A CSV file named "{{.CSVFilename}}" has been attached to this email containing detailed information about all new user registrations.

You can open this file in Excel, Google Sheets, or any spreadsheet application to analyze the data.

This report is generated automatically every day. If you have any questions about the data or need additional reports, please contact the development team.

© {{.Year}} {{.AppName}}. All rights reserved.
This is an automated daily report. Please do not reply to this email.`
