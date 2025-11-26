package templates

import (
	"bttb/utils"
	"fmt"
	"time"
)

// AdminDigestUser represents a user in the admin digest
type AdminDigestUser struct {
	Email     string
	FirstName string
	LastName  string
	CreatedAt time.Time
}

// AdminDigestEmailData holds data specific to admin digest emails
type AdminDigestEmailData struct {
	NewUsers  []AdminDigestUser
	UserCount int
	TemplateData
}

// GetAdminDigestEmailTemplate returns both HTML and plain text versions of the admin digest email
func GetAdminDigestEmailTemplate(params AdminDigestEmailData) (string, string, error) {
	params.Year = time.Now().Year()
	params.AppName = utils.GetEnv("APP_NAME", "GO-APP")
	params.UserCount = len(params.NewUsers)

	// Get HTML version
	htmlContent, err := executeTemplate(adminDigestHTMLTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute HTML template: %w", err)
	}

	// Get plain text version
	textContent, err := executeTemplate(adminDigestTextTemplate, params)
	if err != nil {
		return "", "", fmt.Errorf("failed to execute text template: %w", err)
	}

	return htmlContent, textContent, nil
}

const adminDigestHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Daily User Digest - {{.AppName}}</title>
</head>
<body style="margin: 0; padding: 0; font-family: Arial, sans-serif; background-color: #f4f4f4;">
    <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" style="min-width: 100%;">
        <tr>
            <td align="center" style="padding: 20px 0;">
                <!-- Main content table with max-width -->
                <table role="presentation" width="100%" style="max-width: 600px; margin: 0 auto; background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
                    <tr>
                        <td style="padding: 20px 0; text-align: center; background-color: #ffffff; border-top-left-radius: 8px; border-top-right-radius: 8px;">
                            <h1 style="color: #2C3E50; margin: 0;">{{.AppName}} Admin Digest</h1>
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
                                            Here is your daily digest of new user registrations:
                                        </p>
                                    </td>
                                </tr>
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <div style="background-color: #f8f9fa; padding: 15px; border-radius: 5px; margin: 20px 0;">
                                            <h2 style="margin: 0 0 10px 0; color: #2C3E50;">Summary</h2>
                                            <p style="margin: 0; font-size: 14px; color: #555555;">
                                                <strong>{{.UserCount}} new user{{if ne .UserCount 1}}s{{end}} registered in the last 24 hours</strong>
                                            </p>
                                        </div>
                                    </td>
                                </tr>
                                {{if gt .UserCount 0}}
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <h3 style="color: #2C3E50; margin: 0 0 15px 0;">New Users:</h3>
                                        <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" style="border: 1px solid #ddd; border-collapse: collapse;">
                                            <thead>
                                                <tr style="background-color: #f8f9fa;">
                                                    <th style="padding: 10px; text-align: left; border: 1px solid #ddd; font-weight: bold; color: #2C3E50;">Name</th>
                                                    <th style="padding: 10px; text-align: left; border: 1px solid #ddd; font-weight: bold; color: #2C3E50;">Email</th>
                                                    <th style="padding: 10px; text-align: left; border: 1px solid #ddd; font-weight: bold; color: #2C3E50;">Registered</th>
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {{range .NewUsers}}
                                                <tr>
                                                    <td style="padding: 10px; border: 1px solid #ddd; color: #555555;">
                                                        {{if .FirstName}}{{.FirstName}}{{end}} {{if .LastName}}{{.LastName}}{{end}}
                                                    </td>
                                                    <td style="padding: 10px; border: 1px solid #ddd; color: #555555;">
                                                        {{.Email}}
                                                    </td>
                                                    <td style="padding: 10px; border: 1px solid #ddd; color: #555555;">
                                                        {{.CreatedAt.Format "2006-01-02 15:04"}}
                                                    </td>
                                                </tr>
                                                {{end}}
                                            </tbody>
                                        </table>
                                    </td>
                                </tr>
                                {{end}}
                                <tr>
                                    <td style="padding: 20px 0;">
                                        <p style="margin: 0; font-size: 14px; line-height: 20px; color: #777777;">
                                            This is an automated daily digest. You can manage your admin email preferences by contacting support.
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

const adminDigestTextTemplate = `{{.AppName}} Admin Digest

Hello Admin,

Here is your daily digest of new user registrations:

SUMMARY
--------
{{.UserCount}} new user{{if ne .UserCount 1}}s{{end}} registered in the last 24 hours

{{if gt .UserCount 0}}NEW USERS:
-----------
{{range .NewUsers}}Name: {{if .FirstName}}{{.FirstName}}{{end}} {{if .LastName}}{{.LastName}}{{end}}
Email: {{.Email}}
Registered: {{.CreatedAt.Format "2006-01-02 15:04"}}

{{end}}{{end}}
This is an automated daily digest. You can manage your admin email preferences by contacting support.

© {{.Year}} {{.AppName}}. All rights reserved.
This is an automated message, please do not reply to this email.`
