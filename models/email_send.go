package models

import (
	"bttb/db"
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type EmailSendStatus string

const (
	EmailSendStatusPending EmailSendStatus = "pending"
	EmailSendStatusSending EmailSendStatus = "sending"
	EmailSendStatusSent    EmailSendStatus = "sent"
	EmailSendStatusFailed  EmailSendStatus = "failed"
	EmailSendStatusBounced EmailSendStatus = "bounced"
)

type EmailSend struct {
	ID         int64           `json:"id"`
	EmailID    string          `json:"emailId"`
	FireAt     time.Time       `json:"fireAt"`
	UserID     *string         `json:"userId,omitempty"`
	ToAddress  string          `json:"toAddress"`
	Status     EmailSendStatus `json:"status"`
	Attempts   int             `json:"attempts"`
	ProviderID *string         `json:"providerId,omitempty"`
	Error      *string         `json:"error,omitempty"`
	LockedAt   *time.Time      `json:"lockedAt,omitempty"`
	SentAt     *time.Time      `json:"sentAt,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
}

type EmailSendInsertRow struct {
	UserID    *string
	ToAddress string
}

func BulkInsertEmailSendsTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time, rows []EmailSendInsertRow) error {
	if len(rows) == 0 {
		return nil
	}

	vals := make([]string, 0, len(rows))
	args := make([]any, 0, 2+len(rows)*2)
	args = append(args, emailID, fireAt)
	argIdx := 3
	for _, r := range rows {
		vals = append(vals, fmt.Sprintf("($1, $2, $%d, $%d, 'pending')", argIdx, argIdx+1))
		args = append(args, r.UserID, strings.ToLower(strings.TrimSpace(r.ToAddress)))
		argIdx += 2
	}

	q := `
		INSERT INTO email_sends (email_id, fire_at, user_id, to_address, status)
		VALUES ` + strings.Join(vals, ",") + `
		ON CONFLICT (email_id, fire_at, to_address) DO NOTHING
	`
	_, err := tx.ExecContext(ctx, q, args...)
	return err
}

// ClaimPendingEmailSends atomically moves rows from pending->sending, using SKIP LOCKED.
func ClaimPendingEmailSends(ctx context.Context, limit int) ([]EmailSend, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := db.DB.QueryContext(ctx, `
		UPDATE email_sends
		SET status = 'sending',
			locked_at = NOW(),
			attempts = attempts + 1
		WHERE id IN (
			SELECT id
			FROM email_sends
			WHERE status = 'pending'
			  AND fire_at <= NOW()
			ORDER BY fire_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		RETURNING id, email_id, fire_at, user_id, to_address, status, attempts, provider_id, error, locked_at, sent_at, created_at
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []EmailSend{}
	for rows.Next() {
		var s EmailSend
		var userID sql.NullString
		var providerID sql.NullString
		var errStr sql.NullString
		var lockedAt sql.NullTime
		var sentAt sql.NullTime
		if err := rows.Scan(&s.ID, &s.EmailID, &s.FireAt, &userID, &s.ToAddress, &s.Status, &s.Attempts, &providerID, &errStr, &lockedAt, &sentAt, &s.CreatedAt); err != nil {
			return nil, err
		}
		if userID.Valid {
			v := userID.String
			s.UserID = &v
		}
		if providerID.Valid {
			v := providerID.String
			s.ProviderID = &v
		}
		if errStr.Valid {
			v := errStr.String
			s.Error = &v
		}
		if lockedAt.Valid {
			t := lockedAt.Time
			s.LockedAt = &t
		}
		if sentAt.Valid {
			t := sentAt.Time
			s.SentAt = &t
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func MarkEmailSendSucceeded(ctx context.Context, id int64, providerID *string) error {
	_, err := db.DB.ExecContext(ctx, `
		UPDATE email_sends
		SET status = 'sent',
			provider_id = $2,
			error = NULL,
			sent_at = NOW()
		WHERE id = $1
	`, id, providerID)
	return err
}

func MarkEmailSendFailed(ctx context.Context, id int64, errMsg string, attempts int) error {
	status := "pending"
	if attempts >= 3 {
		status = "failed"
	}
	_, err := db.DB.ExecContext(ctx, `
		UPDATE email_sends
		SET status = $2,
			error = $3
		WHERE id = $1
	`, id, status, errMsg)
	return err
}
