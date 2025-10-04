package jobs

import (
	"bttb-ai/utils"
	"fmt"
	"log"
	"net/smtp"
	"strconv"
	"strings"
)

// EmailConfig holds email configuration
type EmailConfig struct {
	Driver      string
	Host        string
	Port        int
	Username    string
	Password    string
	Encryption  string
	FromAddress string
	FromName    string
}

// GetEmailConfig reads email configuration from environment variables
func GetEmailConfig() EmailConfig {
	driver := utils.GetEnv("MAIL_DRIVER", "smtp")

	config := EmailConfig{
		Driver:      driver,
		Host:        utils.GetEnv("MAIL_HOST", "localhost"),
		Port:        utils.GetEnvAsInt("MAIL_PORT", 587),
		Username:    utils.GetEnv("MAIL_USERNAME", ""),
		Password:    utils.GetEnv("MAIL_PASSWORD", ""),
		Encryption:  utils.GetEnv("MAIL_ENCRYPTION", "tls"),
		FromAddress: utils.GetEnv("MAIL_FROM_ADDRESS", "noreply@localhost"),
		FromName:    utils.GetEnv("MAIL_FROM_NAME", "BTTB AI[Localhost]"),
	}

	return config
}

// EmailJob represents an email to be sent in the background
type EmailJob struct {
	To          string
	Subject     string
	TextContent string // Plain text version
	HTMLContent string // HTML version (optional)
}

// Execute implements the Job interface for EmailJob
func (j EmailJob) Execute() error {
	SendEmail(j)
	return nil
}

// SendEmail sends an email using the configured driver
func SendEmail(job EmailJob) {
	config := GetEmailConfig()

	var err error
	switch config.Driver {
	case "ses":
		err = sendSESEmail(config, job)
	case "smtp":
		err = sendSMTPEmail(config, job)
	default:
		err = fmt.Errorf("unsupported mail driver: %s", config.Driver)
	}

	if err != nil {
		log.Printf("Failed to send email to %s: %v", job.To, err)
	} else {
		log.Printf("Email sent successfully to: %s (Driver: %s)", job.To, config.Driver)
	}
}

// sendSMTPEmail sends email using SMTP (Mailtrap for development)
func sendSMTPEmail(config EmailConfig, job EmailJob) error {
	log.Printf("SMTP Email - From: %s <%s>", config.FromName, config.FromAddress)
	log.Printf("SMTP Email - To: %s", job.To)
	log.Printf("SMTP Email - Subject: %s", job.Subject)
	log.Printf("SMTP Email - Host: %s:%d", config.Host, config.Port)

	// Create multipart email with both text and HTML content
	boundary := "boundary123"
	from := fmt.Sprintf("%s <%s>", config.FromName, config.FromAddress)

	// Build email message
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("From: %s\r\n", from))
	msg.WriteString(fmt.Sprintf("To: %s\r\n", job.To))
	msg.WriteString(fmt.Sprintf("Subject: %s\r\n", job.Subject))
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString(fmt.Sprintf("Content-Type: multipart/alternative; boundary=\"%s\"\r\n", boundary))
	msg.WriteString("\r\n")

	// Text part
	msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	msg.WriteString("\r\n")
	msg.WriteString(job.TextContent)
	msg.WriteString("\r\n")

	// HTML part (if provided)
	if job.HTMLContent != "" {
		msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
		msg.WriteString("\r\n")
		msg.WriteString(job.HTMLContent)
		msg.WriteString("\r\n")
	}

	msg.WriteString(fmt.Sprintf("--%s--\r\n", boundary))

	// Send email
	auth := smtp.PlainAuth("", config.Username, config.Password, config.Host)
	return smtp.SendMail(
		config.Host+":"+strconv.Itoa(config.Port),
		auth,
		config.FromAddress,
		[]string{job.To},
		[]byte(msg.String()),
	)
}

// sendSESEmail sends email using AWS SES
func sendSESEmail(config EmailConfig, job EmailJob) error {
	log.Printf("SES Email - From: %s <%s>", config.FromName, config.FromAddress)
	log.Printf("SES Email - To: %s", job.To)
	log.Printf("SES Email - Subject: %s", job.Subject)

	// TODO: Implement AWS SES using AWS SDK v2 (aws-sdk-go-v2)
	// For now, just log what would be sent

	// Example SES implementation using aws-sdk-go-v2:
	// import "context"
	// import "github.com/aws/aws-sdk-go-v2/aws"
	// import "github.com/aws/aws-sdk-go-v2/config"
	// import "github.com/aws/aws-sdk-go-v2/service/ses"
	// import "github.com/aws/aws-sdk-go-v2/service/ses/types"

	// cfg, err := config.LoadDefaultConfig(context.TODO())
	// if err != nil {
	//     return err
	// }

	// client := ses.NewFromConfig(cfg)

	// // Prepare the email content
	// var body *types.Body
	// if job.HTMLContent != "" {
	//     body = &types.Body{
	//         Html: &types.Content{
	//             Data:    aws.String(job.HTMLContent),
	//             Charset: aws.String("UTF-8"),
	//         },
	//         Text: &types.Content{
	//             Data:    aws.String(job.TextContent),
	//             Charset: aws.String("UTF-8"),
	//         },
	//     }
	// } else {
	//     body = &types.Body{
	//         Text: &types.Content{
	//             Data:    aws.String(job.TextContent),
	//             Charset: aws.String("UTF-8"),
	//         },
	//     }
	// }

	// input := &ses.SendEmailInput{
	//     Destination: &types.Destination{
	//         ToAddresses: []string{job.To},
	//     },
	//     Message: &types.Message{
	//         Body:    body,
	//         Subject: &types.Content{
	//             Data:    aws.String(job.Subject),
	//             Charset: aws.String("UTF-8"),
	//         },
	//     },
	//     Source: aws.String(fmt.Sprintf("%s <%s>", config.FromName, config.FromAddress)),
	// }

	// _, err = client.SendEmail(context.TODO(), input)
	// return err

	return nil
}
