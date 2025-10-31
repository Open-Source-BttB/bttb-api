package jobs

import (
	"bttb/utils"
	"context"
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
		FromName:    utils.GetEnv("MAIL_FROM_NAME", "BTTB AI[Localhost]"),
		Region:      region,
	}

	return cfg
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

	// Create multipart email with both text and HTML content
	boundary := "boundary123"
	from := fmt.Sprintf("%s <%s>", cfg.FromName, cfg.FromAddress)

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

	// Prepare the email content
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
		Source: aws.String(cfg.FromAddress),
	}

	_, err = client.SendEmail(context.Background(), input)
	return err
}
