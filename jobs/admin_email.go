package jobs

import (
	"log"
	"strings"

	"bttb/utils"
)

// GetAdminEmails reads admin email addresses from environment variable
// Returns a list of admin email addresses, or empty slice if not configured
func GetAdminEmails() []string {
	adminEmailsStr := utils.GetEnv("ADMIN_EMAILS", "")
	if adminEmailsStr == "" {
		log.Println("ADMIN_EMAILS environment variable not set, no admin emails will be sent")
		return []string{}
	}

	// Split by comma and trim whitespace
	emails := strings.Split(adminEmailsStr, ",")
	var adminEmails []string

	for _, email := range emails {
		trimmed := strings.TrimSpace(email)
		if trimmed != "" {
			adminEmails = append(adminEmails, trimmed)
		}
	}

	log.Printf("Found %d admin email addresses", len(adminEmails))
	return adminEmails
}
