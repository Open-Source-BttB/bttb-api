package jobs

import (
	"bttb/db"
	"bttb/models"
	"bttb/services/email_render"
	"bttb/services/email_tracking"
	"bttb/utils"
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
)

// ScheduleEmailOutbox runs frequently to drain pending email_sends.
func ScheduleEmailOutbox(scheduler *Scheduler) error {
	return scheduler.AddJob("*/5 * * * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockEmailOutbox, func() error {
			return RunEmailOutboxBatch(context.Background())
		}); err != nil {
			log.Printf("Email outbox failed: %v", err)
		}
	})
}

func RunEmailOutboxBatch(ctx context.Context) error {
	batchSize := utils.GetEnvAsInt("EMAIL_SEND_BATCH_SIZE", 100)
	concurrency := utils.GetEnvAsInt("EMAIL_SEND_CONCURRENCY", 20)
	if concurrency <= 0 {
		concurrency = 20
	}

	sends, err := models.ClaimPendingEmailSends(ctx, batchSize)
	if err != nil {
		return err
	}
	if len(sends) == 0 {
		return nil
	}

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, s := range sends {
		send := s
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if err := processEmailSend(ctx, send); err != nil {
				log.Printf("outbox: send %d failed: %v", send.ID, err)
			}
		}()
	}
	wg.Wait()
	return nil
}

func processEmailSend(ctx context.Context, send models.EmailSend) error {
	email, err := models.GetEmailByID(ctx, send.EmailID)
	if err != nil {
		_ = models.MarkEmailSendFailed(ctx, send.ID, "email not found", send.Attempts)
		return err
	}

	var user *models.User
	if send.UserID != nil {
		u, err := models.GetUserById(*send.UserID)
		if err == nil {
			user = u
		}
	}

	html, err := email_render.RenderForUser(ctx, email, user, send.ToAddress)
	if err != nil {
		_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), send.Attempts)
		return err
	}

	trackingBaseURL := strings.TrimSpace(utils.GetEnv("SES_TRACKING_BASE_URL", ""))
	if trackingBaseURL == "" {
		trackingBaseURL = strings.TrimSpace(utils.GetEnv("APP_URL_API", ""))
	}
	if trackingBaseURL == "" {
		err := fmt.Errorf("missing tracking base URL")
		_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), send.Attempts)
		return err
	}

	trackedHTML, trackedLinks, err := email_tracking.InjectTracking(html, send.TrackingToken, trackingBaseURL, email_tracking.Options{
		ExcludePrefixes: []string{"mailto:", "tel:"},
		ExcludeContains: []string{"/unsubscribe"},
	})
	if err != nil {
		_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), send.Attempts)
		return err
	}

	if len(trackedLinks) > 0 {
		tx, err := db.DB.BeginTx(ctx, nil)
		if err != nil {
			_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), send.Attempts)
			return err
		}
		defer func() { _ = tx.Rollback() }()

		if err := email_tracking.PersistLinks(ctx, tx, send.ID, send.TrackingToken, send.EmailID, trackedLinks); err != nil {
			_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), send.Attempts)
			return err
		}
		if err := tx.Commit(); err != nil {
			_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), send.Attempts)
			return err
		}
	}

	subject := email.Subject
	if subject == "" {
		subject = "Notification"
	}

	text := email_render.StripToText(html)
	configSet := strings.TrimSpace(utils.GetEnv("MAIL_AWS_CONFIG_SET", ""))
	headers := map[string]string{
		email_tracking.EmailSendIDHeader: fmt.Sprintf("%d", send.ID),
	}
	messageID, err := SendEmail(EmailJob{
		To:                   send.ToAddress,
		Subject:              subject,
		TextContent:          text,
		HTMLContent:          trackedHTML,
		ConfigurationSetName: configSet,
		Headers:              headers,
	})
	if err != nil {
		_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), send.Attempts)
		return err
	}
	_ = models.MarkEmailSendSucceeded(ctx, send.ID, &messageID)
	return nil
}
