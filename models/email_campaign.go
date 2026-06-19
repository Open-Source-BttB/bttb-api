package models

import (
	"bttb/db"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"
)

// EmailStatus mirrors the frontend EmailStatus union.
type EmailStatus string

const (
	EmailStatusDraft     EmailStatus = "draft"
	EmailStatusScheduled EmailStatus = "scheduled"
	EmailStatusSent      EmailStatus = "sent"
	EmailStatusActive    EmailStatus = "active"
)

type RecipientMode string

const (
	RecipientModeManual RecipientMode = "manual"
	RecipientModeAll    RecipientMode = "all"
	RecipientModeList   RecipientMode = "list"
)

type ScheduleType string

const (
	ScheduleTypeNone      ScheduleType = "none"
	ScheduleTypeOneTime   ScheduleType = "one-time"
	ScheduleTypeRecurring ScheduleType = "recurring"
)

type EmailRecipients struct {
	Mode    RecipientMode `json:"mode"`
	Emails  []string      `json:"emails"`
	ListIDs []string      `json:"listIds,omitempty"`
}

type EmailSchedule struct {
	Type ScheduleType `json:"type"`

	// one-time
	ScheduledDate     *string `json:"scheduledDate,omitempty"`
	ScheduledTime     *string `json:"scheduledTime,omitempty"`
	ScheduledTimezone *string `json:"scheduledTimezone,omitempty"`

	// recurring
	RecurringDays     []int   `json:"recurringDays,omitempty"`
	RecurringTime     *string `json:"recurringTime,omitempty"`
	RecurringTimezone *string `json:"recurringTimezone,omitempty"`
}

// EmailBlock is stored as JSONB; rendering dispatches based on the embedded "type" field.
type EmailBlock = json.RawMessage

type EmailItem struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Description  *string         `json:"description,omitempty"`
	Subject      string          `json:"subject"`
	Recipients   EmailRecipients `json:"recipients"`
	Blocks       []EmailBlock    `json:"blocks"`
	Schedule     EmailSchedule   `json:"schedule"`
	IsDailyEmail bool            `json:"isDailyEmail"`
	Status       EmailStatus     `json:"status"`
	CreatedAt    time.Time       `json:"createdAt"`
	UpdatedAt    time.Time       `json:"updatedAt"`
	CreatedBy    string          `json:"createdBy"`
	LastSentAt   *time.Time      `json:"lastSentAt,omitempty"`
}

// EmailItemPayload is the create/update payload shape expected by the frontend.
type EmailItemPayload struct {
	Name         string          `json:"name"`
	Description  *string         `json:"description,omitempty"`
	Subject      string          `json:"subject"`
	Recipients   EmailRecipients `json:"recipients"`
	Blocks       []EmailBlock    `json:"blocks"`
	Schedule     EmailSchedule   `json:"schedule"`
	IsDailyEmail bool            `json:"isDailyEmail"`
}

var emailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func NormalizeAndValidateEmails(addrs []string) ([]string, error) {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(addrs))
	for _, raw := range addrs {
		a := strings.ToLower(strings.TrimSpace(raw))
		if a == "" {
			continue
		}
		if !emailRegex.MatchString(a) {
			return nil, fmt.Errorf("invalid email: %s", raw)
		}
		if _, ok := seen[a]; ok {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}

func DeriveEmailStatus(isDaily bool, schedule EmailSchedule) EmailStatus {
	if isDaily {
		return EmailStatusActive
	}
	if schedule.Type == ScheduleTypeOneTime || schedule.Type == ScheduleTypeRecurring {
		return EmailStatusScheduled
	}
	return EmailStatusDraft
}

// ListEmails returns all emails ordered by updated_at DESC (as required by the UI).
// When includeInternal is true, internal campaigns are included in the result set.
func ListEmails(ctx context.Context, includeInternal bool) ([]EmailItem, error) {
	query := `
		SELECT
			e.id, e.name, e.description, e.subject, e.recipients_mode, e.blocks, e.schedule,
			e.is_daily_email, e.status, e.created_at, e.updated_at, e.last_sent_at,
			COALESCE(u.email, e.created_by_user_id::text) AS created_by
		FROM emails e
		LEFT JOIN users u ON u.id = e.created_by_user_id`
	if !includeInternal {
		query += `
		WHERE e.internal = FALSE`
	}
	query += `
		ORDER BY e.updated_at DESC`
	rows, err := db.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []EmailItem
	for rows.Next() {
		var (
			item           EmailItem
			description    sql.NullString
			recipientsMode string
			blocksRaw      []byte
			scheduleRaw    []byte
			status         string
			lastSent       sql.NullTime
		)
		if err := rows.Scan(
			&item.ID, &item.Name, &description, &item.Subject, &recipientsMode, &blocksRaw, &scheduleRaw,
			&item.IsDailyEmail, &status, &item.CreatedAt, &item.UpdatedAt, &lastSent, &item.CreatedBy,
		); err != nil {
			return nil, err
		}
		if description.Valid {
			v := description.String
			item.Description = &v
		}
		if lastSent.Valid {
			t := lastSent.Time
			item.LastSentAt = &t
		}
		item.Status = EmailStatus(status)

		if err := json.Unmarshal(blocksRaw, &item.Blocks); err != nil {
			return nil, fmt.Errorf("unmarshal blocks: %w", err)
		}
		if err := json.Unmarshal(scheduleRaw, &item.Schedule); err != nil {
			return nil, fmt.Errorf("unmarshal schedule: %w", err)
		}

		item.Recipients = EmailRecipients{Mode: RecipientMode(recipientsMode)}
		switch item.Recipients.Mode {
		case RecipientModeManual:
			emails, err := ListManualRecipientsForEmail(ctx, item.ID)
			if err != nil {
				return nil, err
			}
			item.Recipients.Emails = emails
		case RecipientModeList:
			listIDs, err := ListRecipientListIDsForEmail(ctx, item.ID)
			if err != nil {
				return nil, err
			}
			item.Recipients.ListIDs = listIDs
			item.Recipients.Emails = []string{}
		case RecipientModeAll:
			item.Recipients.Emails = []string{}
		default:
			// Unknown mode: keep empty recipients; caller can treat as validation error elsewhere.
			item.Recipients.Emails = []string{}
		}

		list = append(list, item)
	}
	return list, rows.Err()
}

func GetEmailByID(ctx context.Context, id string) (*EmailItem, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT
			e.id, e.name, e.description, e.subject, e.recipients_mode, e.blocks, e.schedule,
			e.is_daily_email, e.status, e.created_at, e.updated_at, e.last_sent_at,
			COALESCE(u.email, e.created_by_user_id::text) AS created_by
		FROM emails e
		LEFT JOIN users u ON u.id = e.created_by_user_id
		WHERE e.id = $1
		LIMIT 1
	`, id)

	var (
		item           EmailItem
		description    sql.NullString
		recipientsMode string
		blocksRaw      []byte
		scheduleRaw    []byte
		status         string
		lastSent       sql.NullTime
	)
	if err := row.Scan(
		&item.ID, &item.Name, &description, &item.Subject, &recipientsMode, &blocksRaw, &scheduleRaw,
		&item.IsDailyEmail, &status, &item.CreatedAt, &item.UpdatedAt, &lastSent, &item.CreatedBy,
	); err != nil {
		return nil, err
	}
	if description.Valid {
		v := description.String
		item.Description = &v
	}
	if lastSent.Valid {
		t := lastSent.Time
		item.LastSentAt = &t
	}
	item.Status = EmailStatus(status)

	if err := json.Unmarshal(blocksRaw, &item.Blocks); err != nil {
		return nil, fmt.Errorf("unmarshal blocks: %w", err)
	}
	if err := json.Unmarshal(scheduleRaw, &item.Schedule); err != nil {
		return nil, fmt.Errorf("unmarshal schedule: %w", err)
	}

	item.Recipients = EmailRecipients{Mode: RecipientMode(recipientsMode)}
	switch item.Recipients.Mode {
	case RecipientModeManual:
		emails, err := ListManualRecipientsForEmail(ctx, item.ID)
		if err != nil {
			return nil, err
		}
		item.Recipients.Emails = emails
	case RecipientModeList:
		listIDs, err := ListRecipientListIDsForEmail(ctx, item.ID)
		if err != nil {
			return nil, err
		}
		item.Recipients.ListIDs = listIDs
		item.Recipients.Emails = []string{}
	default:
		item.Recipients.Emails = []string{}
	}

	return &item, nil
}

func CreateEmail(ctx context.Context, createdByUserID string, payload EmailItemPayload) (*EmailItem, error) {
	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	id, err := CreateEmailTx(ctx, tx, createdByUserID, payload)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	// Must load after commit; GetEmailByID uses a separate connection.
	return GetEmailByID(ctx, id)
}

func CreateEmailTx(ctx context.Context, tx *sql.Tx, createdByUserID string, payload EmailItemPayload) (string, error) {
	blocksJSON, err := json.Marshal(payload.Blocks)
	if err != nil {
		return "", err
	}
	scheduleJSON, err := json.Marshal(payload.Schedule)
	if err != nil {
		return "", err
	}

	status := DeriveEmailStatus(payload.IsDailyEmail, payload.Schedule)

	var id string
	var createdAt, updatedAt time.Time
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO emails (name, description, subject, recipients_mode, blocks, schedule, is_daily_email, status, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at
	`, strings.TrimSpace(payload.Name), payload.Description, strings.TrimSpace(payload.Subject), string(payload.Recipients.Mode), blocksJSON, scheduleJSON, payload.IsDailyEmail, string(status), createdByUserID).Scan(&id, &createdAt, &updatedAt); err != nil {
		return "", err
	}

	if err := ReplaceRecipientsTx(ctx, tx, id, payload.Recipients); err != nil {
		return "", err
	}

	if payload.IsDailyEmail {
		if err := SetEmailAsDailyTx(ctx, tx, id); err != nil {
			return "", err
		}
	}

	return id, nil
}

func UpdateEmail(ctx context.Context, id string, payload EmailItemPayload) (*EmailItem, error) {
	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	existing, err := GetEmailByID(ctx, id)
	if err != nil {
		return nil, err
	}

	blocksJSON, err := json.Marshal(payload.Blocks)
	if err != nil {
		return nil, err
	}
	scheduleJSON, err := json.Marshal(payload.Schedule)
	if err != nil {
		return nil, err
	}

	status := DeriveEmailStatus(payload.IsDailyEmail, payload.Schedule)

	_, err = tx.ExecContext(ctx, `
		UPDATE emails
		SET name = $1,
			description = $2,
			subject = $3,
			recipients_mode = $4,
			blocks = $5,
			schedule = $6,
			is_daily_email = $7,
			status = $8,
			updated_at = NOW()
		WHERE id = $9
	`, strings.TrimSpace(payload.Name), payload.Description, strings.TrimSpace(payload.Subject), string(payload.Recipients.Mode), blocksJSON, scheduleJSON, payload.IsDailyEmail, string(status), id)
	if err != nil {
		return nil, err
	}

	if err := ReplaceRecipientsTx(ctx, tx, id, payload.Recipients); err != nil {
		return nil, err
	}

	if !existing.IsDailyEmail && payload.IsDailyEmail {
		if err := SetEmailAsDailyTx(ctx, tx, id); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return GetEmailByID(ctx, id)
}

func DeleteEmail(ctx context.Context, id string) error {
	res, err := db.DB.ExecContext(ctx, `DELETE FROM emails WHERE id = $1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// HasActiveDailyEmailCampaignForDay reports whether *any* email flagged as daily
// (is_daily_email = TRUE) is configured to fire on the day represented by `now` (UTC).
//
// Multiple emails may be flagged daily (Option 2 semantics): the flag means "this
// email suppresses the default daily on the days its own schedule fires". A single
// flagged email firing today is enough for this to return true.
//
// Rules (evaluated per flagged email; the first match short-circuits to true):
//   - If no daily-flagged campaign fires today -> false (legacy default daily should run).
//   - A flagged email that is not in an active/scheduled status is ignored.
//   - If schedule.type == "none"      -> fires every day at the app's default time.
//   - If schedule.type == "recurring" -> fires iff `now`'s weekday in the schedule's
//     timezone is included in RecurringDays.
//   - If schedule.type == "one-time"  -> fires iff `now` (in scheduled tz) is the
//     ScheduledDate.
//
// When false, the legacy default daily email should run as fallback.
func HasActiveDailyEmailCampaignForDay(ctx context.Context, now time.Time) (bool, error) {
	rows, err := db.DB.QueryContext(ctx, `
		SELECT schedule, status
		FROM emails
		WHERE is_daily_email = TRUE
	`)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var scheduleRaw []byte
		var status string
		if err := rows.Scan(&scheduleRaw, &status); err != nil {
			return false, err
		}

		// Only campaigns the dispatcher would actually pick up qualify.
		if status != string(EmailStatusActive) && status != string(EmailStatusScheduled) {
			continue
		}

		var s EmailSchedule
		if err := json.Unmarshal(scheduleRaw, &s); err != nil {
			return false, fmt.Errorf("unmarshal daily campaign schedule: %w", err)
		}

		if dailyCampaignFiresOnDay(s, now) {
			return true, nil
		}
	}

	return false, rows.Err()
}

func dailyCampaignFiresOnDay(s EmailSchedule, now time.Time) bool {
	switch s.Type {
	case ScheduleTypeNone:
		// Daily-flagged with no explicit schedule fires every day.
		return true
	case ScheduleTypeRecurring:
		if len(s.RecurringDays) == 0 || s.RecurringTimezone == nil {
			return false
		}
		loc, err := time.LoadLocation(*s.RecurringTimezone)
		if err != nil {
			return false
		}
		today := int(now.In(loc).Weekday())
		for _, d := range s.RecurringDays {
			if d == today {
				return true
			}
		}
		return false
	case ScheduleTypeOneTime:
		if s.ScheduledDate == nil || s.ScheduledTimezone == nil {
			return false
		}
		loc, err := time.LoadLocation(*s.ScheduledTimezone)
		if err != nil {
			return false
		}
		return now.In(loc).Format("2006-01-02") == *s.ScheduledDate
	default:
		return false
	}
}

// SetEmailAsDailyTx flags this email as a daily email. Multiple emails may be
// flagged daily at once (Option 2 semantics): each one suppresses the default
// daily on the days its own schedule fires, so promoting one no longer demotes
// the others. Must be called in the same tx as the update.
func SetEmailAsDailyTx(ctx context.Context, tx *sql.Tx, emailID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE emails
		SET is_daily_email = TRUE,
			status = 'active',
			updated_at = NOW()
		WHERE id = $1
	`, emailID)
	return err
}

func ReplaceRecipientsTx(ctx context.Context, tx *sql.Tx, emailID string, r EmailRecipients) error {
	mode := r.Mode
	switch mode {
	case RecipientModeManual:
		emails, err := NormalizeAndValidateEmails(r.Emails)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_manual_recipients WHERE email_id = $1`, emailID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_recipient_lists WHERE email_id = $1`, emailID); err != nil {
			return err
		}
		if len(emails) == 0 {
			return nil
		}
		// Multi-row insert.
		vals := make([]string, 0, len(emails))
		args := make([]any, 0, 1+len(emails))
		args = append(args, emailID)
		for i, a := range emails {
			vals = append(vals, fmt.Sprintf("($1, $%d)", i+2))
			args = append(args, a)
		}
		q := `INSERT INTO email_manual_recipients (email_id, address) VALUES ` + strings.Join(vals, ",") + ` ON CONFLICT DO NOTHING`
		_, err = tx.ExecContext(ctx, q, args...)
		return err

	case RecipientModeList:
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_manual_recipients WHERE email_id = $1`, emailID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_recipient_lists WHERE email_id = $1`, emailID); err != nil {
			return err
		}
		listIDs := dedupeStrings(r.ListIDs)
		if len(listIDs) == 0 {
			return nil
		}
		if err := ValidateEmailListIDsExistTx(ctx, tx, listIDs); err != nil {
			return err
		}
		vals := make([]string, 0, len(listIDs))
		args := make([]any, 0, 1+len(listIDs))
		args = append(args, emailID)
		for i, lid := range listIDs {
			vals = append(vals, fmt.Sprintf("($1, $%d)", i+2))
			args = append(args, lid)
		}
		q := `INSERT INTO email_recipient_lists (email_id, email_list_id) VALUES ` + strings.Join(vals, ",") + ` ON CONFLICT DO NOTHING`
		_, err := tx.ExecContext(ctx, q, args...)
		return err

	case RecipientModeAll:
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_manual_recipients WHERE email_id = $1`, emailID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_recipient_lists WHERE email_id = $1`, emailID); err != nil {
			return err
		}
		return nil
	default:
		return fmt.Errorf("invalid recipients.mode: %s", mode)
	}
}

func ListManualRecipientsForEmail(ctx context.Context, emailID string) ([]string, error) {
	rows, err := db.DB.QueryContext(ctx, `SELECT address FROM email_manual_recipients WHERE email_id = $1 ORDER BY address ASC`, emailID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func ListRecipientListIDsForEmail(ctx context.Context, emailID string) ([]string, error) {
	rows, err := db.DB.QueryContext(ctx, `SELECT email_list_id FROM email_recipient_lists WHERE email_id = $1 ORDER BY email_list_id ASC`, emailID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func ValidateEmailListIDsExist(ctx context.Context, listIDs []string) error {
	return ValidateEmailListIDsExistTx(ctx, nil, listIDs)
}

func ValidateEmailListIDsExistTx(ctx context.Context, tx *sql.Tx, listIDs []string) error {
	if len(listIDs) == 0 {
		return errors.New("listIds is required")
	}
	listIDs = dedupeStrings(listIDs)

	var row *sql.Row
	query := `SELECT COUNT(*) FROM email_lists WHERE id = ANY($1::uuid[])`
	if tx != nil {
		row = tx.QueryRowContext(ctx, query, pq.Array(listIDs))
	} else {
		row = db.DB.QueryRowContext(ctx, query, pq.Array(listIDs))
	}
	var count int
	if err := row.Scan(&count); err != nil {
		return err
	}
	if count != len(listIDs) {
		return fmt.Errorf("one or more listIds do not exist")
	}
	return nil
}

func dedupeStrings(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		s := strings.TrimSpace(v)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
