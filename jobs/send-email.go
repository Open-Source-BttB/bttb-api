package jobs

import (
	"bttb/utils"
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"net/smtp"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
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
	Region      string
}

// GetEmailConfig reads email configuration from environment variables
func GetEmailConfig() EmailConfig {
	driver := utils.GetEnv("MAIL_DRIVER", "smtp")

	// Prefer explicit MAIL_AWS_REGION, fallback to AWS_REGION/AWS_DEFAULT_REGION, else empty
	region := utils.GetEnv("MAIL_AWS_REGION", "")
	if region == "" {
		region = utils.GetEnv("AWS_REGION", utils.GetEnv("AWS_DEFAULT_REGION", ""))
	}

	cfg := EmailConfig{
		Driver:      driver,
		Host:        utils.GetEnv("MAIL_HOST", "localhost"),
		Port:        utils.GetEnvAsInt("MAIL_PORT", 587),
		Username:    utils.GetEnv("MAIL_USERNAME", ""),
		Password:    utils.GetEnv("MAIL_PASSWORD", ""),
		Encryption:  utils.GetEnv("MAIL_ENCRYPTION", "tls"),
		FromAddress: utils.GetEnv("MAIL_FROM_ADDRESS", "noreply@localhost"),
		FromName:    utils.GetEnv("MAIL_FROM_NAME", "BTTB.AI"),
		Region:      region,
	}

	return cfg
}

// EmailAttachment represents an email attachment
type EmailAttachment struct {
	Filename    string
	Content     []byte
	ContentType string
}

// EmailJob represents an email to be sent in the background
type EmailJob struct {
	To          string
	Subject     string
	TextContent string            // Plain text version
	HTMLContent string            // HTML version (optional)
	Attachments []EmailAttachment // File attachments (optional)
}

// Execute implements the Job interface for EmailJob
func (j EmailJob) Execute() error {
	SendEmail(j)
	return nil
}

// encodeBase64 encodes bytes to base64 string for email attachments
func encodeBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// SendEmail sends an email using the configured driver
func SendEmail(job EmailJob) {
	emailCfg := GetEmailConfig()

	var err error
	switch emailCfg.Driver {
	case "ses":
		err = sendSESEmail(emailCfg, job)
	case "smtp":
		err = sendSMTPEmail(emailCfg, job)
	default:
		err = fmt.Errorf("unsupported mail driver: %s", emailCfg.Driver)
	}

	if err != nil {
		log.Printf("Failed to send email to %s: %v", job.To, err)
	} else {
		log.Printf("Email sent successfully to: %s (Driver: %s)", job.To, emailCfg.Driver)
	}
}

// sendSMTPEmail sends email using SMTP (Mailtrap for development)
func sendSMTPEmail(cfg EmailConfig, job EmailJob) error {
	log.Printf("SMTP Email - From: %s <%s>", cfg.FromName, cfg.FromAddress)
	log.Printf("SMTP Email - To: %s", job.To)
	log.Printf("SMTP Email - Subject: %s", job.Subject)
	log.Printf("SMTP Email - Host: %s:%d", cfg.Host, cfg.Port)
	log.Printf("SMTP Email - Attachments: %d", len(job.Attachments))

	from := fmt.Sprintf("%s <%s>", cfg.FromName, cfg.FromAddress)

	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("From: %s\r\n", from))
	msg.WriteString(fmt.Sprintf("To: %s\r\n", job.To))
	msg.WriteString(fmt.Sprintf("Subject: %s\r\n", job.Subject))
	msg.WriteString("MIME-Version: 1.0\r\n")

	// Determine content type based on whether we have attachments
	if len(job.Attachments) > 0 {
		// Multipart/mixed for attachments
		boundary := "boundary123"
		msg.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=\"%s\"\r\n", boundary))
		msg.WriteString("\r\n")

		// Alternative part for text/html content
		msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		msg.WriteString("Content-Type: multipart/alternative; boundary=\"altboundary\"\r\n")
		msg.WriteString("\r\n")

		// Text part
		msg.WriteString("--altboundary\r\n")
		msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		msg.WriteString("\r\n")
		msg.WriteString(job.TextContent)
		msg.WriteString("\r\n")

		// HTML part (if provided)
		if job.HTMLContent != "" {
			msg.WriteString("--altboundary\r\n")
			msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
			msg.WriteString("\r\n")
			msg.WriteString(job.HTMLContent)
			msg.WriteString("\r\n")
		}

		msg.WriteString("--altboundary--\r\n")

		// Add attachments
		for _, attachment := range job.Attachments {
			msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
			msg.WriteString(fmt.Sprintf("Content-Type: %s; name=\"%s\"\r\n", attachment.ContentType, attachment.Filename))
			msg.WriteString("Content-Transfer-Encoding: base64\r\n")
			msg.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=\"%s\"\r\n", attachment.Filename))
			msg.WriteString("\r\n")
			msg.WriteString(encodeBase64(attachment.Content))
			msg.WriteString("\r\n")
		}

		msg.WriteString(fmt.Sprintf("--%s--\r\n", boundary))
	} else {
		// Simple multipart/alternative without attachments
		boundary := "boundary123"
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
	}

	// Send email
	auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	return smtp.SendMail(
		cfg.Host+":"+strconv.Itoa(cfg.Port),
		auth,
		cfg.FromAddress,
		[]string{job.To},
		[]byte(msg.String()),
	)
}

// sendSESEmail sends email using AWS SES
func sendSESEmail(cfg EmailConfig, job EmailJob) error {
	log.Printf("SES Email - From: %s <%s>", cfg.FromName, cfg.FromAddress)
	log.Printf("SES Email - To: %s", job.To)
	log.Printf("SES Email - Subject: %s", job.Subject)
	log.Printf("SES Email - Attachments: %d", len(job.Attachments))

	// Load AWS config using the default credential and region chain. On EC2/ECS/EKS,
	// IAM role credentials and instance region will be resolved automatically.
	var loadOpts []func(*awsconfig.LoadOptions) error
	if cfg.Region != "" {
		loadOpts = append(loadOpts, awsconfig.WithRegion(cfg.Region))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), loadOpts...)
	if err != nil {
		return err
	}

	client := ses.NewFromConfig(awsCfg)

	// If we have attachments, we need to use SendRawEmail with a full MIME message
	if len(job.Attachments) > 0 {
		return sendSESRawEmail(cfg, job, client)
	}

	// Simple email without attachments - use SendEmail
	var body *types.Body
	if job.HTMLContent != "" {
		body = &types.Body{
			Html: &types.Content{
				Data:    aws.String(job.HTMLContent),
				Charset: aws.String("UTF-8"),
			},
			Text: &types.Content{
				Data:    aws.String(job.TextContent),
				Charset: aws.String("UTF-8"),
			},
		}
	} else {
		body = &types.Body{
			Text: &types.Content{
				Data:    aws.String(job.TextContent),
				Charset: aws.String("UTF-8"),
			},
		}
	}

	input := &ses.SendEmailInput{
		Destination: &types.Destination{
			ToAddresses: []string{job.To},
		},
		Message: &types.Message{
			Body: body,
			Subject: &types.Content{
				Data:    aws.String(job.Subject),
				Charset: aws.String("UTF-8"),
			},
		},
		// Source must be a verified identity in SES. Use the bare email address.
		Source: aws.String(fmt.Sprintf("%s <%s>", cfg.FromName, cfg.FromAddress)),
	}

	_, err = client.SendEmail(context.Background(), input)
	return err
}

// sendSESRawEmail sends email with attachments using SES SendRawEmail
func sendSESRawEmail(cfg EmailConfig, job EmailJob, client *ses.Client) error {
	from := fmt.Sprintf("%s <%s>", cfg.FromName, cfg.FromAddress)

	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("From: %s\r\n", from))
	msg.WriteString(fmt.Sprintf("To: %s\r\n", job.To))
	msg.WriteString(fmt.Sprintf("Subject: %s\r\n", job.Subject))
	msg.WriteString("MIME-Version: 1.0\r\n")

	// Multipart/mixed for attachments
	boundary := "boundary123"
	msg.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=\"%s\"\r\n", boundary))
	msg.WriteString("\r\n")

	// Alternative part for text/html content
	msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	msg.WriteString("Content-Type: multipart/alternative; boundary=\"altboundary\"\r\n")
	msg.WriteString("\r\n")

	// Text part
	msg.WriteString("--altboundary\r\n")
	msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	msg.WriteString("\r\n")
	msg.WriteString(job.TextContent)
	msg.WriteString("\r\n")

	// HTML part (if provided)
	if job.HTMLContent != "" {
		msg.WriteString("--altboundary\r\n")
		msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
		msg.WriteString("\r\n")
		msg.WriteString(job.HTMLContent)
		msg.WriteString("\r\n")
	}

	msg.WriteString("--altboundary--\r\n")

	// Add attachments
	for _, attachment := range job.Attachments {
		msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		msg.WriteString(fmt.Sprintf("Content-Type: %s; name=\"%s\"\r\n", attachment.ContentType, attachment.Filename))
		msg.WriteString("Content-Transfer-Encoding: base64\r\n")
		msg.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=\"%s\"\r\n", attachment.Filename))
		msg.WriteString("\r\n")
		msg.WriteString(encodeBase64(attachment.Content))
		msg.WriteString("\r\n")
	}

	msg.WriteString(fmt.Sprintf("--%s--\r\n", boundary))

	input := &ses.SendRawEmailInput{
		RawMessage: &types.RawMessage{
			Data: []byte(msg.String()),
		},
		// Source must be a verified identity in SES. Use the bare email address.
		Source:       aws.String(fmt.Sprintf("%s <%s>", cfg.FromName, cfg.FromAddress)),
		Destinations: []string{job.To},
	}

	_, err := client.SendRawEmail(context.Background(), input)
	return err
}
