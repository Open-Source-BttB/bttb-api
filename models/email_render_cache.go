package models

import (
	"bttb/db"
	"context"
	"database/sql"
	"time"
)

func GetEmailRenderCache(ctx context.Context, userID string, templateKey string, cacheDate time.Time) (string, bool, error) {
	var html string
	err := db.DB.QueryRowContext(ctx, `
		SELECT rendered_html
		FROM email_render_cache
		WHERE user_id = $1 AND template_key = $2 AND cache_date = $3
		LIMIT 1
	`, userID, templateKey, cacheDate.Format("2006-01-02")).Scan(&html)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", false, nil
		}
		return "", false, err
	}
	return html, true, nil
}

func PutEmailRenderCache(ctx context.Context, userID string, templateKey string, cacheDate time.Time, html string) error {
	_, err := db.DB.ExecContext(ctx, `
		INSERT INTO email_render_cache (user_id, template_key, cache_date, rendered_html)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, template_key, cache_date)
		DO UPDATE SET rendered_html = EXCLUDED.rendered_html, created_at = NOW()
	`, userID, templateKey, cacheDate.Format("2006-01-02"), html)
	return err
}
