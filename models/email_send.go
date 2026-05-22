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
	ID             int64           `json:"id"`
	EmailID        string          `json:"emailId"`
	FireAt         time.Time       `json:"fireAt"`
	UserID         *string         `json:"userId,omitempty"`
	ToAddress      string          `json:"toAddress"`
	Status         EmailSendStatus `json:"status"`
	Attempts       int             `json:"attempts"`
	TrackingToken  string          `json:"trackingToken"`
	ProviderID     *string         `json:"providerId,omitempty"`
	Error          *string         `json:"error,omitempty"`
	LockedAt       *time.Time      `json:"lockedAt,omitempty"`
	SentAt         *time.Time      `json:"sentAt,omitempty"`
	DeliveredAt    *time.Time      `json:"deliveredAt,omitempty"`
	FirstOpenedAt  *time.Time      `json:"firstOpenedAt,omitempty"`
	LastOpenedAt   *time.Time      `json:"lastOpenedAt,omitempty"`
	FirstClickedAt *time.Time      `json:"firstClickedAt,omitempty"`
	LastClickedAt  *time.Time      `json:"lastClickedAt,omitempty"`
	BouncedAt      *time.Time      `json:"bouncedAt,omitempty"`
	BounceType     *string         `json:"bounceType,omitempty"`
	BounceSubtype  *string         `json:"bounceSubtype,omitempty"`
	ComplainedAt   *time.Time      `json:"complainedAt,omitempty"`
	ComplaintType  *string         `json:"complaintType,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
}

type EmailSendInsertRow struct {
	UserID    *string
	ToAddress string
}

type EmailSendLink struct {
	LinkID int
	URL    string
	IsAuth bool
	Hash   string
}

type EmailTrackingLinkLookup struct {
	URL         string
	IsAuth      bool
	Hash        *string
	EmailSendID int64
	EmailID     string
}

func BulkInsertEmailSendsTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time, rows []EmailSendInsertRow) error {
	if len(rows) == 0 {
		return nil
	}

	const maxRowsPerInsert = 10000
	for start := 0; start < len(rows); start += maxRowsPerInsert {
		end := start + maxRowsPerInsert
		if end > len(rows) {
			end = len(rows)
		}
		if err := bulkInsertEmailSendsChunkTx(ctx, tx, emailID, fireAt, rows[start:end]); err != nil {
			return err
		}
	}
	return nil
}

func bulkInsertEmailSendsChunkTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time, rows []EmailSendInsertRow) error {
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

func CreateEmailSendTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time, userID *string, toAddress string, status EmailSendStatus) (*EmailSend, error) {
	send, _, err := EnsureEmailSendTx(ctx, tx, emailID, fireAt, userID, toAddress, status)
	return send, err
}

// EnsureEmailSendTx inserts a send row or returns the existing one for the same
// (email_id, fire_at, to_address) slot. The bool is true when a new row was created.
func EnsureEmailSendTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time, userID *string, toAddress string, status EmailSendStatus) (*EmailSend, bool, error) {
	toAddress = strings.ToLower(strings.TrimSpace(toAddress))
	send := &EmailSend{
		EmailID:   emailID,
		FireAt:    fireAt,
		UserID:    userID,
		ToAddress: toAddress,
		Status:    status,
	}

	row := tx.QueryRowContext(ctx, `
		INSERT INTO email_sends (email_id, fire_at, user_id, to_address, status)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (email_id, fire_at, to_address) DO NOTHING
		RETURNING id, tracking_token, created_at, status
	`, emailID, fireAt, userID, toAddress, status)

	var returnedStatus string
	if err := row.Scan(&send.ID, &send.TrackingToken, &send.CreatedAt, &returnedStatus); err == nil {
		send.Status = EmailSendStatus(returnedStatus)
		return send, true, nil
	} else if err != sql.ErrNoRows {
		return nil, false, err
	}

	existing, err := GetEmailSendBySlotTx(ctx, tx, emailID, fireAt, toAddress)
	if err != nil {
		return nil, false, err
	}
	return existing, false, nil
}

func GetEmailSendBySlotTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time, toAddress string) (*EmailSend, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id, tracking_token, created_at, status
		FROM email_sends
		WHERE email_id = $1 AND fire_at = $2 AND to_address = $3
		LIMIT 1
	`, emailID, fireAt, strings.ToLower(strings.TrimSpace(toAddress)))

	send := &EmailSend{
		EmailID:   emailID,
		FireAt:    fireAt,
		ToAddress: strings.ToLower(strings.TrimSpace(toAddress)),
	}
	var status string
	if err := row.Scan(&send.ID, &send.TrackingToken, &send.CreatedAt, &status); err != nil {
		return nil, err
	}
	send.Status = EmailSendStatus(status)
	return send, nil
}

func ResetEmailSendForRetryTx(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE email_sends
		SET status = 'sending',
		    error = NULL
		WHERE id = $1
	`, id)
	return err
}

// PersistEmailTrackingLinksTx stores tracked link targets (redirect + link reports).
func PersistEmailTrackingLinksTx(ctx context.Context, tx *sql.Tx, emailSendID int64, trackingToken string, emailID string, links []EmailSendLink) error {
	if len(links) == 0 {
		return nil
	}

	lookupVals := make([]string, 0, len(links))
	lookupArgs := make([]any, 0, 2+len(links)*5)
	lookupArgs = append(lookupArgs, trackingToken, emailID)
	argIdx := 3
	for _, link := range links {
		lookupVals = append(lookupVals, fmt.Sprintf("($1, $%d, $%d, $%d, $2, $%d, $%d)", argIdx, argIdx+1, argIdx+2, argIdx+3, argIdx+4))
		var hashPtr *string
		if link.Hash != "" {
			h := link.Hash
			hashPtr = &h
		}
		lookupArgs = append(lookupArgs, link.LinkID, strings.TrimSpace(link.URL), emailSendID, link.IsAuth, hashPtr)
		argIdx += 5
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO email_tracking_links_lookup (token, link_id, url, email_send_id, email_id, is_auth, hash)
		VALUES `+strings.Join(lookupVals, ",")+`
		ON CONFLICT (token, link_id) DO UPDATE SET
			url = EXCLUDED.url,
			email_send_id = EXCLUDED.email_send_id,
			email_id = EXCLUDED.email_id,
			is_auth = EXCLUDED.is_auth,
			hash = EXCLUDED.hash
	`, lookupArgs...)
	return err
}

func LookupEmailSendByTrackingToken(ctx context.Context, trackingToken string) (*EmailSend, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT id, email_id, tracking_token
		FROM email_sends
		WHERE tracking_token = $1
		LIMIT 1
	`, trackingToken)

	send := &EmailSend{}
	if err := row.Scan(&send.ID, &send.EmailID, &send.TrackingToken); err != nil {
		return nil, err
	}
	return send, nil
}

func LookupTrackedEmailLink(ctx context.Context, trackingToken string, linkID int) (*EmailTrackingLinkLookup, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT url, email_send_id, email_id, is_auth, hash
		FROM email_tracking_links_lookup
		WHERE token = $1 AND link_id = $2
		LIMIT 1
	`, trackingToken, linkID)

	lookup := &EmailTrackingLinkLookup{}
	var hash sql.NullString
	if err := row.Scan(&lookup.URL, &lookup.EmailSendID, &lookup.EmailID, &lookup.IsAuth, &hash); err != nil {
		return nil, err
	}
	if hash.Valid {
		lookup.Hash = &hash.String
	}
	return lookup, nil
}

func GetEmailSendByProviderAndRecipient(ctx context.Context, providerID string, recipient string) (*EmailSend, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT id, email_id, tracking_token, to_address
		FROM email_sends
		WHERE provider_id = $1
		  AND lower(to_address) = lower($2)
		LIMIT 1
	`, providerID, recipient)

	send := &EmailSend{}
	if err := row.Scan(&send.ID, &send.EmailID, &send.TrackingToken, &send.ToAddress); err != nil {
		return nil, err
	}
	return send, nil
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
		RETURNING id, email_id, fire_at, user_id, to_address, status, attempts, tracking_token, provider_id, error, locked_at, sent_at,
		          delivered_at, first_opened_at, last_opened_at, first_clicked_at, last_clicked_at, bounced_at, bounce_type, bounce_subtype,
		          complained_at, complaint_type, created_at
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []EmailSend{}
	for rows.Next() {
		var s EmailSend
		var userID sql.NullString
		var trackingToken string
		var providerID sql.NullString
		var errStr sql.NullString
		var lockedAt sql.NullTime
		var sentAt sql.NullTime
		var deliveredAt sql.NullTime
		var firstOpenedAt sql.NullTime
		var lastOpenedAt sql.NullTime
		var firstClickedAt sql.NullTime
		var lastClickedAt sql.NullTime
		var bouncedAt sql.NullTime
		var bounceType sql.NullString
		var bounceSubtype sql.NullString
		var complainedAt sql.NullTime
		var complaintType sql.NullString
		if err := rows.Scan(
			&s.ID, &s.EmailID, &s.FireAt, &userID, &s.ToAddress, &s.Status, &s.Attempts, &trackingToken, &providerID, &errStr, &lockedAt, &sentAt,
			&deliveredAt, &firstOpenedAt, &lastOpenedAt, &firstClickedAt, &lastClickedAt, &bouncedAt, &bounceType, &bounceSubtype,
			&complainedAt, &complaintType, &s.CreatedAt,
		); err != nil {
			return nil, err
		}
		s.TrackingToken = trackingToken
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
		if deliveredAt.Valid {
			t := deliveredAt.Time
			s.DeliveredAt = &t
		}
		if firstOpenedAt.Valid {
			t := firstOpenedAt.Time
			s.FirstOpenedAt = &t
		}
		if lastOpenedAt.Valid {
			t := lastOpenedAt.Time
			s.LastOpenedAt = &t
		}
		if firstClickedAt.Valid {
			t := firstClickedAt.Time
			s.FirstClickedAt = &t
		}
		if lastClickedAt.Valid {
			t := lastClickedAt.Time
			s.LastClickedAt = &t
		}
		if bouncedAt.Valid {
			t := bouncedAt.Time
			s.BouncedAt = &t
		}
		if bounceType.Valid {
			v := bounceType.String
			s.BounceType = &v
		}
		if bounceSubtype.Valid {
			v := bounceSubtype.String
			s.BounceSubtype = &v
		}
		if complainedAt.Valid {
			t := complainedAt.Time
			s.ComplainedAt = &t
		}
		if complaintType.Valid {
			v := complaintType.String
			s.ComplaintType = &v
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func MarkEmailSendSucceeded(ctx context.Context, id int64, providerID *string) error {
	if providerID != nil && strings.TrimSpace(*providerID) == "" {
		providerID = nil
	}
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
