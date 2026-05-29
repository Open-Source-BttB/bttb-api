package jobs

import (
	"bttb/db"
	"bttb/models"
	"bttb/services/email_tracking"
	"bttb/utils"
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	legacyDailyEmailOnce         sync.Once
	legacyDailyEmailID           string
	legacyDailyEmailErr          error
	legacySurveyCandidateOnce    sync.Once
	legacySurveyCandidateEmailID string
	legacySurveyCandidateErr     error
)

func InitTrackedInternalEmails(ctx context.Context) error {
	if _, err := resolveInternalEmailID(ctx, models.InternalEmailNameLegacyDailyReminder, "Daily Reminder - Please check your account"); err != nil {
		return err
	}
	if _, err := resolveInternalEmailID(ctx, models.InternalEmailNameLegacySurveyMonkeyNewCandidates, "Survey Results Analysis"); err != nil {
		return err
	}
	if err := models.BackfillScheduleRunsFromSends(ctx); err != nil {
		return err
	}
	return nil
}

func sendTrackedInternalEmail(ctx context.Context, internalEmailName string, subject string, userID *string, to string, text string, html string) error {
	emailID, err := resolveInternalEmailID(ctx, internalEmailName, subject)
	if err != nil {
		return err
	}

	fireAt := time.Now().UTC().Truncate(24 * time.Hour)
	return sendTrackedEmail(ctx, emailID, fireAt, userID, to, subject, text, html)
}

func sendTrackedEmail(ctx context.Context, emailID string, fireAt time.Time, userID *string, to string, subject string, text string, html string) error {
	trackingBaseURL := strings.TrimSpace(utils.GetEnv("SES_TRACKING_BASE_URL", ""))
	if trackingBaseURL == "" {
		trackingBaseURL = strings.TrimSpace(utils.GetEnv("APP_URL_API", ""))
	}
	if trackingBaseURL == "" {
		return errors.New("missing tracking base URL")
	}

	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := models.EnsureScheduleRunTx(ctx, tx, emailID, fireAt); err != nil {
		return err
	}

	send, created, err := models.EnsureEmailSendTx(ctx, tx, emailID, fireAt, userID, to, models.EmailSendStatusSending)
	if err != nil {
		return err
	}
	if created {
		if err := models.IncrementScheduleRunRecipientsTx(ctx, tx, emailID, fireAt, 1); err != nil {
			return err
		}
	}
	if !created {
		switch send.Status {
		case models.EmailSendStatusSent, models.EmailSendStatusSending:
			log.Printf("Tracked email already queued/sent for %s on %s; skipping duplicate", strings.ToLower(strings.TrimSpace(to)), fireAt.Format("2006-01-02"))
			return nil
		case models.EmailSendStatusFailed:
			if err := models.ResetEmailSendForRetryTx(ctx, tx, send.ID); err != nil {
				return err
			}
			send.Status = models.EmailSendStatusSending
		default:
			log.Printf("Tracked email slot already exists for %s on %s (status=%s); skipping duplicate", strings.ToLower(strings.TrimSpace(to)), fireAt.Format("2006-01-02"), send.Status)
			return nil
		}
	}

	trackedHTML, trackedLinks, err := email_tracking.InjectTracking(html, send.TrackingToken, trackingBaseURL, email_tracking.Options{
		ExcludePrefixes: []string{"mailto:", "tel:"},
		ExcludeContains: []string{"/unsubscribe"},
	})
	if err != nil {
		return err
	}

	if err := email_tracking.PersistLinks(ctx, tx, send.ID, send.TrackingToken, emailID, trackedLinks); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	messageID, err := SendEmail(EmailJob{
		To:                   to,
		Subject:              subject,
		TextContent:          text,
		HTMLContent:          trackedHTML,
		ConfigurationSetName: strings.TrimSpace(utils.GetEnv("MAIL_AWS_CONFIG_SET", "")),
		Headers: map[string]string{
			email_tracking.EmailSendIDHeader: stringFromInt64(send.ID),
		},
	})
	if err != nil {
		_ = models.MarkEmailSendFailed(ctx, send.ID, err.Error(), 3)
		return err
	}
	return models.MarkEmailSendSucceeded(ctx, send.ID, &messageID)
}

func resolveInternalEmailID(ctx context.Context, internalEmailName string, subject string) (string, error) {
	switch internalEmailName {
	case models.InternalEmailNameLegacyDailyReminder:
		legacyDailyEmailOnce.Do(func() {
			legacyDailyEmailID, legacyDailyEmailErr = models.EnsureInternalEmail(ctx, internalEmailName, subject, models.RecipientModeAll)
		})
		return legacyDailyEmailID, legacyDailyEmailErr
	case models.InternalEmailNameLegacySurveyMonkeyNewCandidates:
		legacySurveyCandidateOnce.Do(func() {
			legacySurveyCandidateEmailID, legacySurveyCandidateErr = models.EnsureInternalEmail(ctx, internalEmailName, subject, models.RecipientModeManual)
		})
		return legacySurveyCandidateEmailID, legacySurveyCandidateErr
	default:
		return models.EnsureInternalEmail(ctx, internalEmailName, subject, models.RecipientModeManual)
	}
}

func stringFromInt64(value int64) string {
	return strings.TrimSpace(strconv.FormatInt(value, 10))
}
