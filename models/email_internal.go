package models

import (
	"bttb/db"
	"context"
	"database/sql"
	"strings"
)

const (
	InternalEmailNameLegacyDailyReminder             = "_system:legacy-daily-reminder"
	InternalEmailNameLegacySurveyMonkeyNewCandidates = "_system:legacy-survey-monkey-new-candidates"
)

func EnsureInternalEmail(ctx context.Context, name string, subject string, recipientsMode RecipientMode) (string, error) {
	name = strings.TrimSpace(name)

	if id, err := lookupInternalEmailByName(ctx, name); err != nil {
		return "", err
	} else if id != "" {
		return id, nil
	}

	// After migration 000024 down/up, existing rows keep internal=FALSE. Reclaim
	// instead of inserting another duplicate.
	if isSystemInternalEmailName(name) {
		if id, err := reclaimOrphanedSystemInternalEmail(ctx, name); err != nil {
			return "", err
		} else if id != "" {
			return id, nil
		}
	}

	createdByUserID, err := lookupInternalEmailOwner(ctx)
	if err != nil {
		return "", err
	}

	row := db.DB.QueryRowContext(ctx, `
		INSERT INTO emails (
			name, description, subject, recipients_mode, blocks, schedule,
			is_daily_email, status, created_by_user_id, internal
		)
		VALUES ($1, NULL, $2, $3, '[]'::jsonb, '{}'::jsonb, FALSE, 'draft', $4, TRUE)
		RETURNING id
	`, name, strings.TrimSpace(subject), string(recipientsMode), createdByUserID)

	var id string
	if err := row.Scan(&id); err != nil {
		if isUniqueConstraintError(err) {
			if id, lookupErr := lookupInternalEmailByName(ctx, name); lookupErr != nil {
				return "", lookupErr
			} else if id != "" {
				return id, nil
			}
			if id, reclaimErr := reclaimOrphanedSystemInternalEmail(ctx, name); reclaimErr != nil {
				return "", reclaimErr
			} else if id != "" {
				return id, nil
			}
		}
		return "", err
	}
	return id, nil
}

func lookupInternalEmailByName(ctx context.Context, name string) (string, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT id
		FROM emails
		WHERE internal = TRUE AND name = $1
		LIMIT 1
	`, name)

	var id string
	if err := row.Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return id, nil
}

func reclaimOrphanedSystemInternalEmail(ctx context.Context, name string) (string, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT e.id
		FROM emails e
		WHERE e.name = $1
		ORDER BY (
			SELECT COUNT(*)::bigint FROM email_sends s WHERE s.email_id = e.id
		) DESC, e.created_at ASC
		LIMIT 1
	`, name)

	var id string
	if err := row.Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}

	if _, err := db.DB.ExecContext(ctx, `
		UPDATE emails
		SET internal = TRUE,
		    updated_at = NOW()
		WHERE id = $1
	`, id); err != nil {
		return "", err
	}
	return id, nil
}

func isSystemInternalEmailName(name string) bool {
	return strings.HasPrefix(name, "_system:")
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "duplicate key value") || strings.Contains(msg, "unique constraint")
}

func lookupInternalEmailOwner(ctx context.Context) (string, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT u.id
		FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		ORDER BY
			CASE ur.role
				WHEN 'developer' THEN 1
				WHEN 'super-admin' THEN 2
				WHEN 'admin' THEN 3
				ELSE 4
			END,
			u.created_at ASC
		LIMIT 1
	`)

	var userID string
	if err := row.Scan(&userID); err != nil {
		return "", err
	}
	return userID, nil
}
