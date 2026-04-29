package email_render

import (
	"bttb/db"
	"bttb/models"
	"context"
	"fmt"
	"html"
	"strings"
	"time"
)

func renderProgressSummary(ctx context.Context, user *models.User) string {
	since := time.Now().Add(-7 * 24 * time.Hour)

	var convCount int
	_ = db.DB.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM chat_conversations
		WHERE user_id = $1 AND updated_at >= $2
	`, user.ID, since).Scan(&convCount)

	var workoutsCompleted int
	_ = db.DB.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM workout_tracking
		WHERE user_id = $1 AND complete > 0 AND updated_at >= $2
	`, user.ID, since).Scan(&workoutsCompleted)

	lines := []string{
		fmt.Sprintf("In the last 7 days: %d conversations, %d workouts completed.", convCount, workoutsCompleted),
	}
	return `<div style="margin:12px 0; font-size:14px; line-height:1.5; color:#111;">` + html.EscapeString(strings.Join(lines, " ")) + `</div>`
}
