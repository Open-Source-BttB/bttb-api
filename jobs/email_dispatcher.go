package jobs

import (
	"bttb/db"
	"bttb/models"
	"bttb/utils"
	"context"
	"database/sql"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

// ScheduleEmailDispatcher runs the dispatcher every minute.
func ScheduleEmailDispatcher(scheduler *Scheduler) error {
	return scheduler.AddJob("0 * * * * *", func() {
		if err := WithPgAdvisoryLock(context.Background(), LockEmailDispatcher, func() error {
			return RunEmailDispatcher(context.Background())
		}); err != nil {
			log.Printf("Email dispatcher failed: %v", err)
		}
	})
}

func RunEmailDispatcher(ctx context.Context) error {
	// For MVP, we load all scheduled/active campaigns and compute next fire time in code.
	rows, err := db.DB.QueryContext(ctx, `
		SELECT id
		FROM emails
		WHERE status IN ('scheduled','active')
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, id := range ids {
		email, err := models.GetEmailByID(ctx, id)
		if err != nil {
			continue
		}
		next, ok := computeNextFireUTC(now, email)
		if !ok {
			continue
		}
		if next.After(now) {
			continue
		}
		// Fire if we have not already fired for this slot.
		if err := materializeRunAndRecipients(ctx, email, next); err != nil {
			// Unique constraint on (email_id, fire_at) is the idempotency mechanism.
			if !isUniqueViolation(err) {
				log.Printf("dispatcher: materialize run failed for %s: %v", email.ID, err)
			}
			continue
		}
	}
	return nil
}

// MaterializeEmailSendNow is called by POST /emails/:id/send-now.
func MaterializeEmailSendNow(ctx context.Context, email *models.EmailItem, fireAt time.Time) error {
	return materializeRunAndRecipients(ctx, email, fireAt.UTC())
}

func materializeRunAndRecipients(ctx context.Context, email *models.EmailItem, fireAt time.Time) error {
	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Create run row (unique per (email_id, fire_at)).
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO email_schedule_runs (email_id, fire_at)
		VALUES ($1, $2)
	`, email.ID, fireAt); err != nil {
		return err
	}

	var (
		recipientRows   []models.EmailSendInsertRow
		recipientsCount int
	)
	switch email.Recipients.Mode {
	case models.RecipientModeManual:
		emails, err := models.ListManualRecipientsForEmail(ctx, email.ID)
		if err != nil {
			return err
		}
		recipientRows, err = resolveAddressesToUsers(ctx, tx, emails)
		if err != nil {
			return err
		}
		recipientRows, err = filterRecipientsByNotificationPreference(recipientRows)
		if err != nil {
			return err
		}
		recipientsCount = len(recipientRows)
	case models.RecipientModeList:
		addrs, err := listAddressesForEmailLists(ctx, tx, email.ID)
		if err != nil {
			return err
		}
		recipientRows, err = resolveAddressesToUsers(ctx, tx, addrs)
		if err != nil {
			return err
		}
		recipientRows, err = filterRecipientsByNotificationPreference(recipientRows)
		if err != nil {
			return err
		}
		recipientsCount = len(recipientRows)
	case models.RecipientModeAll:
		recipientsCount, err = materializeAllUsersRecipients(ctx, tx, email.ID, fireAt)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid recipients.mode: %s", email.Recipients.Mode)
	}

	if len(recipientRows) > 0 {
		if err := models.BulkInsertEmailSendsTx(ctx, tx, email.ID, fireAt, recipientRows); err != nil {
			return err
		}
	}

	// Update run counts
	if _, err := tx.ExecContext(ctx, `
		UPDATE email_schedule_runs
		SET recipients_count = $3
		WHERE email_id = $1 AND fire_at = $2
	`, email.ID, fireAt, recipientsCount); err != nil {
		return err
	}

	// Update email row
	status := string(email.Status)
	if email.Status == models.EmailStatusScheduled && email.Schedule.Type == models.ScheduleTypeOneTime {
		status = string(models.EmailStatusSent)
	}
	if email.IsDailyEmail || email.Schedule.Type == models.ScheduleTypeRecurring {
		// Keep active for recurring/daily.
		status = string(models.EmailStatusActive)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE emails
		SET last_sent_at = NOW(),
			status = $2,
			updated_at = NOW()
		WHERE id = $1
	`, email.ID, status); err != nil {
		return err
	}

	return tx.Commit()
}

func materializeAllUsersRecipients(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time) (int, error) {
	const batchSize = 500
	total := 0

	for offset := 0; ; offset += batchSize {
		users, err := models.ListUsersBatch(batchSize, offset)
		if err != nil {
			return 0, err
		}
		if len(users) == 0 {
			break
		}

		recipientRows := make([]models.EmailSendInsertRow, 0, len(users))
		for _, u := range users {
			uid := u.ID
			recipientRows = append(recipientRows, models.EmailSendInsertRow{
				UserID:    &uid,
				ToAddress: strings.ToLower(strings.TrimSpace(u.Email)),
			})
		}

		recipientRows, err = filterRecipientsByNotificationPreference(recipientRows)
		if err != nil {
			return 0, err
		}
		if len(recipientRows) == 0 {
			continue
		}
		if err := models.BulkInsertEmailSendsTx(ctx, tx, emailID, fireAt, recipientRows); err != nil {
			return 0, err
		}
		total += len(recipientRows)
	}

	return total, nil
}

func resolveAddressesToUsers(ctx context.Context, tx *sql.Tx, emails []string) ([]models.EmailSendInsertRow, error) {
	norm, err := models.NormalizeAndValidateEmails(emails)
	if err != nil {
		return nil, err
	}
	if len(norm) == 0 {
		return []models.EmailSendInsertRow{}, nil
	}

	// Load matching users for personalization.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, lower(email) AS email
		FROM users
		WHERE lower(email) = ANY($1)
	`, pq.Array(norm))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	userByEmail := map[string]string{}
	for rows.Next() {
		var id string
		var email string
		if err := rows.Scan(&id, &email); err != nil {
			return nil, err
		}
		userByEmail[email] = id
	}

	out := make([]models.EmailSendInsertRow, 0, len(norm))
	for _, a := range norm {
		if uid, ok := userByEmail[a]; ok {
			u := uid
			out = append(out, models.EmailSendInsertRow{UserID: &u, ToAddress: a})
		} else {
			out = append(out, models.EmailSendInsertRow{UserID: nil, ToAddress: a})
		}
	}
	return out, nil
}

func listAddressesForEmailLists(ctx context.Context, tx *sql.Tx, emailID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT la.address
		FROM email_recipient_lists erl
		JOIN email_list_addresses la ON la.email_list_id = erl.email_list_id
		WHERE erl.email_id = $1
		ORDER BY la.address ASC
	`, emailID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, strings.ToLower(strings.TrimSpace(a)))
	}
	return out, rows.Err()
}

// filterRecipientsByNotificationPreference removes recipients who opted out of
// notification emails (same rule as jobs.processConfirmedUsersBatch). Rows with
// no UserID (manual address with no matching account) are left as-is.
func filterRecipientsByNotificationPreference(rows []models.EmailSendInsertRow) ([]models.EmailSendInsertRow, error) {
	if len(rows) == 0 {
		return rows, nil
	}
	seen := map[string]struct{}{}
	userIDs := make([]string, 0)
	for _, r := range rows {
		if r.UserID == nil {
			continue
		}
		id := *r.UserID
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		userIDs = append(userIDs, id)
	}
	if len(userIDs) == 0 {
		return rows, nil
	}
	unsubMap, err := models.LoadEmailUnsubscribedCategoryMapForUsers(userIDs)
	if err != nil {
		return nil, err
	}
	out := make([]models.EmailSendInsertRow, 0, len(rows))
	for _, r := range rows {
		if r.UserID == nil {
			out = append(out, r)
			continue
		}
		if !models.UserAcceptsNotificationEmails(unsubMap, *r.UserID) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func streamAllUsersForCampaigns(ctx context.Context, tx *sql.Tx) ([]models.EmailSendInsertRow, error) {
	// Same user list as the legacy daily email (ListUsersBatch). Unsubscribe
	// filtering is applied in filterRecipientsByNotificationPreference.
	const batchSize = 500
	out := []models.EmailSendInsertRow{}
	for offset := 0; ; offset += batchSize {
		users, err := models.ListUsersBatch(batchSize, offset)
		if err != nil {
			return nil, err
		}
		if len(users) == 0 {
			break
		}
		for _, u := range users {
			uid := u.ID
			out = append(out, models.EmailSendInsertRow{UserID: &uid, ToAddress: strings.ToLower(strings.TrimSpace(u.Email))})
		}
	}
	return out, nil
}

func computeNextFireUTC(nowUTC time.Time, email *models.EmailItem) (time.Time, bool) {
	switch email.Schedule.Type {
	case models.ScheduleTypeOneTime:
		if email.Schedule.ScheduledDate == nil || email.Schedule.ScheduledTime == nil || email.Schedule.ScheduledTimezone == nil {
			return time.Time{}, false
		}
		loc, err := time.LoadLocation(*email.Schedule.ScheduledTimezone)
		if err != nil {
			return time.Time{}, false
		}
		t, err := time.ParseInLocation("2006-01-02 15:04", *email.Schedule.ScheduledDate+" "+*email.Schedule.ScheduledTime, loc)
		if err != nil {
			return time.Time{}, false
		}
		return t.UTC(), true
	case models.ScheduleTypeRecurring:
		if email.Schedule.RecurringTime == nil || email.Schedule.RecurringTimezone == nil || len(email.Schedule.RecurringDays) == 0 {
			return time.Time{}, false
		}
		loc, err := time.LoadLocation(*email.Schedule.RecurringTimezone)
		if err != nil {
			return time.Time{}, false
		}
		return nextWeekdayAt(nowUTC, loc, email.Schedule.RecurringDays, *email.Schedule.RecurringTime), true
	case models.ScheduleTypeNone:
		if !email.IsDailyEmail {
			return time.Time{}, false
		}
		// Daily default: 09:00 in APP_DEFAULT_TZ.
		appTz := strings.TrimSpace(utils.GetEnv("APP_DEFAULT_TZ", "UTC"))
		loc, err := time.LoadLocation(appTz)
		if err != nil {
			loc = time.UTC
		}
		return nextDailyAt(nowUTC, loc, "09:00"), true
	default:
		return time.Time{}, false
	}
}

func nextDailyAt(nowUTC time.Time, loc *time.Location, hhmm string) time.Time {
	// The dispatcher runs on minute boundaries, but time.Now() includes sub-second jitter.
	// Truncate to the minute so "09:00" doesn't get treated as "in the past" at 09:00:00.123.
	localNow := nowUTC.In(loc).Truncate(time.Minute)
	// Today at hhmm
	candidate := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), parseHH(hhmm), parseMM(hhmm), 0, 0, loc)
	if candidate.Before(localNow) {
		candidate = candidate.Add(24 * time.Hour)
	}
	return candidate.UTC()
}

func nextWeekdayAt(nowUTC time.Time, loc *time.Location, days []int, hhmm string) time.Time {
	// See note in nextDailyAt: avoid sub-second skew.
	localNow := nowUTC.In(loc).Truncate(time.Minute)
	best := time.Time{}
	for _, d := range days {
		// Find next date with weekday d.
		for add := 0; add <= 7; add++ {
			c := localNow.AddDate(0, 0, add)
			if int(c.Weekday()) != d {
				continue
			}
			candidate := time.Date(c.Year(), c.Month(), c.Day(), parseHH(hhmm), parseMM(hhmm), 0, 0, loc)
			if candidate.Before(localNow) {
				continue
			}
			if best.IsZero() || candidate.Before(best) {
				best = candidate
			}
			break
		}
	}
	if best.IsZero() {
		// Fallback: one week from now at time.
		best = time.Date(localNow.Year(), localNow.Month(), localNow.Day(), parseHH(hhmm), parseMM(hhmm), 0, 0, loc).Add(7 * 24 * time.Hour)
	}
	return best.UTC()
}

func parseHH(hhmm string) int {
	if len(hhmm) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(hhmm[0:2])
	return n
}

func parseMM(hhmm string) int {
	if len(hhmm) < 5 {
		return 0
	}
	n, _ := strconv.Atoi(hhmm[3:5])
	return n
}

func isUniqueViolation(err error) bool {
	// lib/pq and pgx differ; keep simple string check for now.
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "duplicate key value") || strings.Contains(err.Error(), "unique constraint")
}
