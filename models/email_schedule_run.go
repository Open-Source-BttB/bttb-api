package models

import (
	"bttb/db"
	"context"
	"database/sql"
	"time"
)

// EnsureScheduleRunTx creates a schedule-run ledger row for (email_id, fire_at) if missing.
func EnsureScheduleRunTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO email_schedule_runs (email_id, fire_at)
		VALUES ($1, $2)
		ON CONFLICT (email_id, fire_at) DO NOTHING
	`, emailID, fireAt.UTC())
	return err
}

// IncrementScheduleRunRecipientsTx bumps recipients_count for an existing run row.
func IncrementScheduleRunRecipientsTx(ctx context.Context, tx *sql.Tx, emailID string, fireAt time.Time, delta int) error {
	if delta == 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE email_schedule_runs
		SET recipients_count = recipients_count + $3
		WHERE email_id = $1 AND fire_at = $2
	`, emailID, fireAt.UTC(), delta)
	return err
}

// BackfillScheduleRunsFromSends inserts schedule-run rows for send batches that never
// went through the dispatcher (e.g. legacy/internal tracked sends).
func BackfillScheduleRunsFromSends(ctx context.Context) error {
	_, err := db.DB.ExecContext(ctx, `
		INSERT INTO email_schedule_runs (email_id, fire_at, recipients_count, started_at, completed_at)
		SELECT
			s.email_id,
			s.fire_at,
			COUNT(*)::int,
			MIN(s.created_at),
			MAX(COALESCE(s.sent_at, s.delivered_at))
		FROM email_sends s
		WHERE NOT EXISTS (
			SELECT 1
			FROM email_schedule_runs r
			WHERE r.email_id = s.email_id AND r.fire_at = s.fire_at
		)
		GROUP BY s.email_id, s.fire_at
		ON CONFLICT (email_id, fire_at) DO NOTHING
	`)
	return err
}
