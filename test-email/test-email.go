package main

import (
	"bttb-ai/jobs"
	"bttb-ai/routes"
	"bttb-ai/templates"
	"fmt"
	"time"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		fmt.Println("No .env file found")
	}

	routes.InitBackgroundServices()

	config := jobs.GetEmailConfig()
	fmt.Printf("Current Email Driver: %s\n", config.Driver)
	fmt.Printf("Host: %s:%d\n", config.Host, config.Port)
	fmt.Printf("From: %s <%s>\n", config.FromName, config.FromAddress)

	// Test sending an email
	emailData := templates.LoginEmailData{
		Name:     "User", // You might want to get the actual user name from the email
		LoginURL: "http://localhost:8080/auth/magic-link?hash=1234567890",
	}

	htmlContent, textContent, err := templates.GetLoginEmailTemplate(emailData)
	if err != nil {
		fmt.Println("Failed to generate email template:", err)
		return
	}

	jobs.SendEmailJobWithTemplate("testHTMLAndText@example.com", "Test 33 Email - HTML and Text", textContent, htmlContent)
	// jobs.SendEmailJob("testHTMLAndText@example.com", "Test 33 Email - HTML and Text", textContent)

	// Wait a bit for the background job to be processed
	fmt.Println("Email job queued. Waiting for processing...")
	time.Sleep(2 * time.Second)
	fmt.Println("Test completed.")
}
