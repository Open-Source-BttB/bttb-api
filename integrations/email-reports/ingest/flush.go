package ingest

import (
	"bttb/db"
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const maxEventsPerInsert = 1000

func flushBatch(ctx context.Context, batch []Event) error {
	if len(batch) == 0 {
		return nil
	}

	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for start := 0; start < len(batch); start += maxEventsPerInsert {
		end := start + maxEventsPerInsert
		if end > len(batch) {
			end = len(batch)
		}
		if err := insertEventsChunkTx(ctx, tx, batch[start:end]); err != nil {
			return err
		}
	}

	if err := updateOpensTx(ctx, tx, batch); err != nil {
		return err
	}
	if err := updateClicksTx(ctx, tx, batch); err != nil {
		return err
	}
	if err := updateDeliveriesTx(ctx, tx, batch); err != nil {
		return err
	}
	if err := updateBouncesTx(ctx, tx, batch); err != nil {
		return err
	}
	if err := updateComplaintsTx(ctx, tx, batch); err != nil {
		return err
	}

	return tx.Commit()
}

func insertEventsChunkTx(ctx context.Context, tx *sql.Tx, batch []Event) error {
	vals := make([]string, 0, len(batch))
	args := make([]any, 0, len(batch)*9)
	argIdx := 1
	for _, event := range batch {
		vals = append(vals, fmt.Sprintf("($%d::bigint,$%d::uuid,$%d::text,$%d::text,$%d::smallint,$%d::text,$%d::inet,$%d::jsonb,$%d::timestamptz)", argIdx, argIdx+1, argIdx+2, argIdx+3, argIdx+4, argIdx+5, argIdx+6, argIdx+7, argIdx+8))
		args = append(args,
			event.EmailSendID,
			event.EmailID,
			string(event.EventType),
			event.ProviderID,
			event.LinkID,
			event.UserAgent,
			event.IP,
			nullIfEmptyJSON(event.Payload),
			event.OccurredAt.UTC(),
		)
		argIdx += 9
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO email_events (
			email_send_id, email_id, event_type, provider_id, link_id, user_agent, ip, payload, occurred_at
		)
		VALUES `+strings.Join(vals, ",")+`
	`, args...)
	return err
}

type timeRangeUpdate struct {
	SendID  int64
	FirstAt time.Time
	LastAt  time.Time
}

type deliveryUpdate struct {
	SendID      int64
	DeliveredAt time.Time
}

type bounceUpdate struct {
	SendID      int64
	BouncedAt   time.Time
	BounceType  *string
	BounceSub   *string
	IsPermanent bool
}

type complaintUpdate struct {
	SendID        int64
	ComplainedAt  time.Time
	ComplaintType *string
}

func updateOpensTx(ctx context.Context, tx *sql.Tx, batch []Event) error {
	updates := collectRanges(batch, EventTypeOpen)
	if len(updates) == 0 {
		return nil
	}
	return execRangeUpdateTx(ctx, tx, updates, "first_opened_at", "last_opened_at")
}

func updateClicksTx(ctx context.Context, tx *sql.Tx, batch []Event) error {
	updates := collectRanges(batch, EventTypeClick)
	if len(updates) == 0 {
		return nil
	}
	return execRangeUpdateTx(ctx, tx, updates, "first_clicked_at", "last_clicked_at")
}

func updateDeliveriesTx(ctx context.Context, tx *sql.Tx, batch []Event) error {
	updates := make([]deliveryUpdate, 0)
	seen := map[int64]time.Time{}
	for _, event := range batch {
		if event.EventType != EventTypeDelivery || event.EmailSendID == nil {
			continue
		}
		id := *event.EmailSendID
		when := event.OccurredAt.UTC()
		if prev, ok := seen[id]; !ok || when.Before(prev) {
			seen[id] = when
		}
	}
	for id, when := range seen {
		updates = append(updates, deliveryUpdate{SendID: id, DeliveredAt: when})
	}
	if len(updates) == 0 {
		return nil
	}

	vals := make([]string, 0, len(updates))
	args := make([]any, 0, len(updates)*2)
	argIdx := 1
	for _, update := range updates {
		vals = append(vals, fmt.Sprintf("($%d::bigint,$%d::timestamptz)", argIdx, argIdx+1))
		args = append(args, update.SendID, update.DeliveredAt)
		argIdx += 2
	}

	_, err := tx.ExecContext(ctx, `
		WITH data(email_send_id, delivered_at) AS (
			VALUES `+strings.Join(vals, ",")+`
		)
		UPDATE email_sends s
		SET delivered_at = COALESCE(s.delivered_at, data.delivered_at)
		FROM data
		WHERE s.id = data.email_send_id
	`, args...)
	return err
}

func updateBouncesTx(ctx context.Context, tx *sql.Tx, batch []Event) error {
	seen := map[int64]bounceUpdate{}
	for _, event := range batch {
		if event.EventType != EventTypeBounce || event.EmailSendID == nil {
			continue
		}
		id := *event.EmailSendID
		update := seen[id]
		if update.SendID == 0 || event.OccurredAt.Before(update.BouncedAt) {
			update.SendID = id
			update.BouncedAt = event.OccurredAt.UTC()
			update.BounceType = event.BounceType
			update.BounceSub = event.BounceSubtype
			update.IsPermanent = strings.EqualFold(derefString(event.BounceType), "Permanent")
		}
		seen[id] = update
	}
	if len(seen) == 0 {
		return nil
	}

	updates := make([]bounceUpdate, 0, len(seen))
	for _, update := range seen {
		updates = append(updates, update)
	}

	vals := make([]string, 0, len(updates))
	args := make([]any, 0, len(updates)*5)
	argIdx := 1
	for _, update := range updates {
		vals = append(vals, fmt.Sprintf("($%d::bigint,$%d::timestamptz,$%d::text,$%d::text,$%d::boolean)", argIdx, argIdx+1, argIdx+2, argIdx+3, argIdx+4))
		args = append(args, update.SendID, update.BouncedAt, update.BounceType, update.BounceSub, update.IsPermanent)
		argIdx += 5
	}

	_, err := tx.ExecContext(ctx, `
		WITH data(email_send_id, bounced_at, bounce_type, bounce_subtype, is_permanent) AS (
			VALUES `+strings.Join(vals, ",")+`
		)
		UPDATE email_sends s
		SET bounced_at = COALESCE(s.bounced_at, data.bounced_at),
			bounce_type = COALESCE(s.bounce_type, data.bounce_type),
			bounce_subtype = COALESCE(s.bounce_subtype, data.bounce_subtype),
			status = CASE WHEN data.is_permanent THEN 'bounced' ELSE s.status END
		FROM data
		WHERE s.id = data.email_send_id
	`, args...)
	return err
}

func updateComplaintsTx(ctx context.Context, tx *sql.Tx, batch []Event) error {
	seen := map[int64]complaintUpdate{}
	for _, event := range batch {
		if event.EventType != EventTypeComplaint || event.EmailSendID == nil {
			continue
		}
		id := *event.EmailSendID
		update := seen[id]
		if update.SendID == 0 || event.OccurredAt.Before(update.ComplainedAt) {
			update.SendID = id
			update.ComplainedAt = event.OccurredAt.UTC()
			update.ComplaintType = event.ComplaintType
		}
		seen[id] = update
	}
	if len(seen) == 0 {
		return nil
	}

	updates := make([]complaintUpdate, 0, len(seen))
	for _, update := range seen {
		updates = append(updates, update)
	}

	vals := make([]string, 0, len(updates))
	args := make([]any, 0, len(updates)*3)
	argIdx := 1
	for _, update := range updates {
		vals = append(vals, fmt.Sprintf("($%d::bigint,$%d::timestamptz,$%d::text)", argIdx, argIdx+1, argIdx+2))
		args = append(args, update.SendID, update.ComplainedAt, update.ComplaintType)
		argIdx += 3
	}

	_, err := tx.ExecContext(ctx, `
		WITH data(email_send_id, complained_at, complaint_type) AS (
			VALUES `+strings.Join(vals, ",")+`
		)
		UPDATE email_sends s
		SET complained_at = COALESCE(s.complained_at, data.complained_at),
			complaint_type = COALESCE(s.complaint_type, data.complaint_type)
		FROM data
		WHERE s.id = data.email_send_id
	`, args...)
	return err
}

func collectRanges(batch []Event, eventType EventType) []timeRangeUpdate {
	seen := map[int64]timeRangeUpdate{}
	for _, event := range batch {
		if event.EventType != eventType || event.EmailSendID == nil {
			continue
		}
		id := *event.EmailSendID
		when := event.OccurredAt.UTC()
		update, ok := seen[id]
		if !ok {
			seen[id] = timeRangeUpdate{SendID: id, FirstAt: when, LastAt: when}
			continue
		}
		if when.Before(update.FirstAt) {
			update.FirstAt = when
		}
		if when.After(update.LastAt) {
			update.LastAt = when
		}
		seen[id] = update
	}

	out := make([]timeRangeUpdate, 0, len(seen))
	for _, update := range seen {
		out = append(out, update)
	}
	return out
}

func execRangeUpdateTx(ctx context.Context, tx *sql.Tx, updates []timeRangeUpdate, firstColumn string, lastColumn string) error {
	vals := make([]string, 0, len(updates))
	args := make([]any, 0, len(updates)*3)
	argIdx := 1
	for _, update := range updates {
		vals = append(vals, fmt.Sprintf("($%d::bigint,$%d::timestamptz,$%d::timestamptz)", argIdx, argIdx+1, argIdx+2))
		args = append(args, update.SendID, update.FirstAt, update.LastAt)
		argIdx += 3
	}

	query := fmt.Sprintf(`
		WITH data(email_send_id, first_at, last_at) AS (
			VALUES %s
		)
		UPDATE email_sends s
		SET %s = COALESCE(s.%s, data.first_at),
			%s = CASE
				WHEN s.%s IS NULL THEN data.last_at
				WHEN data.last_at > s.%s THEN data.last_at
				ELSE s.%s
			END
		FROM data
		WHERE s.id = data.email_send_id
	`, strings.Join(vals, ","), firstColumn, firstColumn, lastColumn, lastColumn, lastColumn, lastColumn)
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func nullIfEmptyJSON(payload []byte) any {
	if len(payload) == 0 {
		return nil
	}
	return string(payload)
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
