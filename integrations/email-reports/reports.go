package emailreports

import (
	"bttb/db"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"strings"
	"time"
)

type DailyMetricPoint struct {
	Day           string `json:"day"`
	Sent          int    `json:"sent"`
	Delivered     int    `json:"delivered"`
	OpenedUnique  int    `json:"openedUnique"`
	OpenedTotal   int    `json:"openedTotal"`
	ClickedUnique int    `json:"clickedUnique"`
	ClickedTotal  int    `json:"clickedTotal"`
	Bounced       int    `json:"bounced"`
	Complained    int    `json:"complained"`
}

type CampaignReport struct {
	EmailID       string             `json:"emailId"`
	From          time.Time          `json:"from"`
	To            time.Time          `json:"to"`
	Sent          int                `json:"sent"`
	Delivered     int                `json:"delivered"`
	OpenedUnique  int                `json:"openedUnique"`
	OpenedTotal   int                `json:"openedTotal"`
	ClickedUnique int                `json:"clickedUnique"`
	ClickedTotal  int                `json:"clickedTotal"`
	Bounced       int                `json:"bounced"`
	Complained    int                `json:"complained"`
	OpenRate      float64            `json:"openRate"`
	ClickRate     float64            `json:"clickRate"`
	CTOR          float64            `json:"ctor"`
	BounceRate    float64            `json:"bounceRate"`
	ComplaintRate float64            `json:"complaintRate"`
	Series        []DailyMetricPoint `json:"series"`
}

type RunReport struct {
	RunID         int64      `json:"runId"`
	FireAt        time.Time  `json:"fireAt"`
	Recipients    int        `json:"recipients"`
	Sent          int        `json:"sent"`
	Delivered     int        `json:"delivered"`
	OpenedUnique  int        `json:"openedUnique"`
	OpenedTotal   int        `json:"openedTotal"`
	ClickedUnique int        `json:"clickedUnique"`
	ClickedTotal  int        `json:"clickedTotal"`
	Bounced       int        `json:"bounced"`
	Complained    int        `json:"complained"`
	StartedAt     time.Time  `json:"startedAt"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
}

type RecipientStat struct {
	EmailSendID    int64      `json:"emailSendId"`
	ToAddress      string     `json:"toAddress"`
	Status         string     `json:"status"`
	SentAt         *time.Time `json:"sentAt,omitempty"`
	DeliveredAt    *time.Time `json:"deliveredAt,omitempty"`
	FirstOpenedAt  *time.Time `json:"firstOpenedAt,omitempty"`
	LastOpenedAt   *time.Time `json:"lastOpenedAt,omitempty"`
	FirstClickedAt *time.Time `json:"firstClickedAt,omitempty"`
	LastClickedAt  *time.Time `json:"lastClickedAt,omitempty"`
	BouncedAt      *time.Time `json:"bouncedAt,omitempty"`
	BounceType     *string    `json:"bounceType,omitempty"`
	BounceSubtype  *string    `json:"bounceSubtype,omitempty"`
	ComplainedAt   *time.Time `json:"complainedAt,omitempty"`
	ComplaintType  *string    `json:"complaintType,omitempty"`
	OpenCount      int        `json:"openCount"`
	ClickCount     int        `json:"clickCount"`
}

type LinkStat struct {
	URL          string `json:"url"`
	IsAuth       bool   `json:"isAuth"`
	UniqueClicks int    `json:"uniqueClicks"`
	TotalClicks  int    `json:"totalClicks"`
}

type RecipientLinkStat struct {
	URL        string     `json:"url"`
	IsAuth     bool       `json:"isAuth"`
	ClickCount int        `json:"clickCount"`
	LastClick  *time.Time `json:"lastClick,omitempty"`
}

type RecipientStatsPage struct {
	Items    []RecipientStat `json:"items"`
	Total    int             `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
}

func GetCampaignReport(ctx context.Context, emailID string, from time.Time, to time.Time) (*CampaignReport, error) {
	report := &CampaignReport{
		EmailID: emailID,
		From:    from.UTC(),
		To:      to.UTC(),
	}

	row := db.DB.QueryRowContext(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE s.status IN ('sent','bounced')) AS sent,
			COUNT(*) FILTER (WHERE s.delivered_at IS NOT NULL) AS delivered,
			COUNT(*) FILTER (WHERE s.first_opened_at IS NOT NULL) AS opened_unique,
			COALESCE((
				SELECT COUNT(*)
				FROM email_events e
				WHERE e.email_id = $1 AND e.event_type = 'open' AND e.occurred_at BETWEEN $2 AND $3
			), 0) AS opened_total,
			COUNT(*) FILTER (WHERE s.first_clicked_at IS NOT NULL) AS clicked_unique,
			COALESCE((
				SELECT COUNT(*)
				FROM email_events e
				WHERE e.email_id = $1 AND e.event_type = 'click' AND e.occurred_at BETWEEN $2 AND $3
			), 0) AS clicked_total,
			COUNT(*) FILTER (WHERE s.bounced_at IS NOT NULL) AS bounced,
			COUNT(*) FILTER (WHERE s.complained_at IS NOT NULL) AS complained
		FROM email_sends s
		WHERE s.email_id = $1 AND s.fire_at BETWEEN $2 AND $3
	`, emailID, from.UTC(), to.UTC())
	if err := row.Scan(
		&report.Sent,
		&report.Delivered,
		&report.OpenedUnique,
		&report.OpenedTotal,
		&report.ClickedUnique,
		&report.ClickedTotal,
		&report.Bounced,
		&report.Complained,
	); err != nil {
		return nil, err
	}

	report.OpenRate = percent(report.OpenedUnique, report.Delivered)
	report.ClickRate = percent(report.ClickedUnique, report.Delivered)
	report.CTOR = percent(report.ClickedUnique, report.OpenedUnique)
	report.BounceRate = percent(report.Bounced, report.Sent)
	report.ComplaintRate = percent(report.Complained, report.Sent)

	series, err := listDailySeries(ctx, emailID, from, to)
	if err != nil {
		return nil, err
	}
	report.Series = series
	return report, nil
}

func ListRunReports(ctx context.Context, emailID string, from time.Time, to time.Time) ([]RunReport, error) {
	rows, err := db.DB.QueryContext(ctx, `
		SELECT
			r.id,
			r.fire_at,
			r.recipients_count,
			r.started_at,
			r.completed_at,
			COALESCE(SUM(CASE WHEN s.status IN ('sent','bounced') THEN 1 ELSE 0 END), 0) AS sent,
			COALESCE(SUM(CASE WHEN s.delivered_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS delivered,
			COALESCE(SUM(CASE WHEN s.first_opened_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS opened_unique,
			COALESCE((
				SELECT COUNT(*)
				FROM email_events e
				JOIN email_sends s2 ON s2.id = e.email_send_id
				WHERE s2.email_id = r.email_id AND s2.fire_at = r.fire_at AND e.event_type = 'open'
			), 0) AS opened_total,
			COALESCE(SUM(CASE WHEN s.first_clicked_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS clicked_unique,
			COALESCE((
				SELECT COUNT(*)
				FROM email_events e
				JOIN email_sends s2 ON s2.id = e.email_send_id
				WHERE s2.email_id = r.email_id AND s2.fire_at = r.fire_at AND e.event_type = 'click'
			), 0) AS clicked_total,
			COALESCE(SUM(CASE WHEN s.bounced_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS bounced,
			COALESCE(SUM(CASE WHEN s.complained_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS complained
		FROM email_schedule_runs r
		LEFT JOIN email_sends s ON s.email_id = r.email_id AND s.fire_at = r.fire_at
		WHERE r.email_id = $1 AND r.fire_at BETWEEN $2 AND $3
		GROUP BY r.id, r.fire_at, r.recipients_count, r.started_at, r.completed_at, r.email_id
		ORDER BY r.fire_at DESC
	`, emailID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RunReport, 0)
	for rows.Next() {
		var run RunReport
		var completedAt sql.NullTime
		if err := rows.Scan(
			&run.RunID,
			&run.FireAt,
			&run.Recipients,
			&run.StartedAt,
			&completedAt,
			&run.Sent,
			&run.Delivered,
			&run.OpenedUnique,
			&run.OpenedTotal,
			&run.ClickedUnique,
			&run.ClickedTotal,
			&run.Bounced,
			&run.Complained,
		); err != nil {
			return nil, err
		}
		if completedAt.Valid {
			t := completedAt.Time
			run.CompletedAt = &t
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

func ListRecipientStats(ctx context.Context, emailID string, from time.Time, to time.Time, filter string, search string, page int, pageSize int) (*RecipientStatsPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 100
	}

	where, args := buildRecipientWhere(emailID, from, to, filter, search)

	var total int
	countQuery := `SELECT COUNT(*) FROM email_sends s` + where
	if err := db.DB.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, err
	}

	listArgs := append(append([]any{}, args...), (page-1)*pageSize, pageSize)
	offsetIdx := len(args) + 1
	limitIdx := len(args) + 2
	listQuery := `
		SELECT
			s.id, s.to_address, s.status, s.sent_at, s.delivered_at,
			s.first_opened_at, s.last_opened_at, s.first_clicked_at, s.last_clicked_at,
			s.bounced_at, s.bounce_type, s.bounce_subtype, s.complained_at, s.complaint_type,
			COALESCE((SELECT COUNT(*) FROM email_events e WHERE e.email_send_id = s.id AND e.event_type = 'open'), 0),
			COALESCE((SELECT COUNT(*) FROM email_events e WHERE e.email_send_id = s.id AND e.event_type = 'click'), 0)
		FROM email_sends s` + where +
		fmt.Sprintf(` ORDER BY s.fire_at DESC, s.id DESC OFFSET $%d LIMIT $%d`, offsetIdx, limitIdx)

	rows, err := db.DB.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]RecipientStat, 0)
	for rows.Next() {
		stat, err := scanRecipientStat(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, stat)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &RecipientStatsPage{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func ListLinkStats(ctx context.Context, emailID string, from time.Time, to time.Time) ([]LinkStat, error) {
	rows, err := db.DB.QueryContext(ctx, `
		SELECT
			l.url,
			l.is_auth,
			COUNT(DISTINCT e.email_send_id) FILTER (WHERE e.event_type = 'click') AS unique_clicks,
			COUNT(e.id) FILTER (WHERE e.event_type = 'click') AS total_clicks
		FROM email_tracking_links_lookup l
		JOIN email_sends s ON s.id = l.email_send_id
		LEFT JOIN email_events e
			ON e.email_send_id = l.email_send_id
			AND e.link_id = l.link_id
			AND e.event_type = 'click'
			AND e.occurred_at BETWEEN $2 AND $3
		WHERE s.email_id = $1 AND s.fire_at BETWEEN $2 AND $3
		GROUP BY l.url, l.is_auth
		ORDER BY total_clicks DESC, l.url ASC
	`, emailID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]LinkStat, 0)
	for rows.Next() {
		var stat LinkStat
		if err := rows.Scan(&stat.URL, &stat.IsAuth, &stat.UniqueClicks, &stat.TotalClicks); err != nil {
			return nil, err
		}
		out = append(out, stat)
	}
	return out, rows.Err()
}

func ListRecipientLinkStats(ctx context.Context, emailID string, emailSendID int64) ([]RecipientLinkStat, error) {
	rows, err := db.DB.QueryContext(ctx, `
		SELECT
			l.url,
			l.is_auth,
			COUNT(e.id) AS click_count,
			MAX(e.occurred_at) AS last_click
		FROM email_tracking_links_lookup l
		LEFT JOIN email_events e
			ON e.email_send_id = l.email_send_id
			AND e.link_id = l.link_id
			AND e.event_type = 'click'
		WHERE l.email_send_id = $1 AND l.email_id = $2
		GROUP BY l.url, l.is_auth
		ORDER BY click_count DESC, l.url ASC
	`, emailSendID, emailID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RecipientLinkStat, 0)
	for rows.Next() {
		var stat RecipientLinkStat
		var lastClick sql.NullTime
		if err := rows.Scan(&stat.URL, &stat.IsAuth, &stat.ClickCount, &lastClick); err != nil {
			return nil, err
		}
		stat.LastClick = timePtr(lastClick)
		out = append(out, stat)
	}
	return out, rows.Err()
}

func ExportRecipientCSV(ctx context.Context, emailID string, from time.Time, to time.Time) ([]byte, error) {
	page, err := ListRecipientStats(ctx, emailID, from, to, "", "", 1, 100000)
	if err != nil {
		return nil, err
	}
	stats := page.Items

	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{
		"email_send_id",
		"to_address",
		"status",
		"sent_at",
		"delivered_at",
		"first_opened_at",
		"last_opened_at",
		"first_clicked_at",
		"last_clicked_at",
		"bounced_at",
		"bounce_type",
		"bounce_subtype",
		"complained_at",
		"complaint_type",
		"open_count",
		"click_count",
	}); err != nil {
		return nil, err
	}

	for _, stat := range stats {
		if err := writer.Write([]string{
			fmt.Sprintf("%d", stat.EmailSendID),
			stat.ToAddress,
			stat.Status,
			formatTime(stat.SentAt),
			formatTime(stat.DeliveredAt),
			formatTime(stat.FirstOpenedAt),
			formatTime(stat.LastOpenedAt),
			formatTime(stat.FirstClickedAt),
			formatTime(stat.LastClickedAt),
			formatTime(stat.BouncedAt),
			derefString(stat.BounceType),
			derefString(stat.BounceSubtype),
			formatTime(stat.ComplainedAt),
			derefString(stat.ComplaintType),
			fmt.Sprintf("%d", stat.OpenCount),
			fmt.Sprintf("%d", stat.ClickCount),
		}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return []byte(builder.String()), nil
}

func listDailySeries(ctx context.Context, emailID string, from time.Time, to time.Time) ([]DailyMetricPoint, error) {
	rows, err := db.DB.QueryContext(ctx, `
		WITH sends AS (
			SELECT
				date_trunc('day', s.fire_at)::date AS day,
				COUNT(*) FILTER (WHERE s.status IN ('sent','bounced')) AS sent,
				COUNT(*) FILTER (WHERE s.delivered_at IS NOT NULL) AS delivered,
				COUNT(*) FILTER (WHERE s.first_opened_at IS NOT NULL) AS opened_unique,
				COUNT(*) FILTER (WHERE s.first_clicked_at IS NOT NULL) AS clicked_unique,
				COUNT(*) FILTER (WHERE s.bounced_at IS NOT NULL) AS bounced,
				COUNT(*) FILTER (WHERE s.complained_at IS NOT NULL) AS complained
			FROM email_sends s
			WHERE s.email_id = $1 AND s.fire_at BETWEEN $2 AND $3
			GROUP BY 1
		),
		events AS (
			SELECT
				date_trunc('day', e.occurred_at)::date AS day,
				COUNT(*) FILTER (WHERE e.event_type = 'open') AS opened_total,
				COUNT(*) FILTER (WHERE e.event_type = 'click') AS clicked_total
			FROM email_events e
			WHERE e.email_id = $1 AND e.occurred_at BETWEEN $2 AND $3
			GROUP BY 1
		)
		SELECT
			COALESCE(s.day, e.day)::text,
			COALESCE(s.sent, 0),
			COALESCE(s.delivered, 0),
			COALESCE(s.opened_unique, 0),
			COALESCE(e.opened_total, 0),
			COALESCE(s.clicked_unique, 0),
			COALESCE(e.clicked_total, 0),
			COALESCE(s.bounced, 0),
			COALESCE(s.complained, 0)
		FROM sends s
		FULL OUTER JOIN events e ON e.day = s.day
		ORDER BY COALESCE(s.day, e.day) ASC
	`, emailID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DailyMetricPoint, 0)
	for rows.Next() {
		var point DailyMetricPoint
		if err := rows.Scan(
			&point.Day,
			&point.Sent,
			&point.Delivered,
			&point.OpenedUnique,
			&point.OpenedTotal,
			&point.ClickedUnique,
			&point.ClickedTotal,
			&point.Bounced,
			&point.Complained,
		); err != nil {
			return nil, err
		}
		out = append(out, point)
	}
	return out, rows.Err()
}

func buildRecipientWhere(emailID string, from time.Time, to time.Time, filter string, search string) (string, []any) {
	args := []any{emailID, from.UTC(), to.UTC()}
	where := ` WHERE s.email_id = $1 AND s.fire_at BETWEEN $2 AND $3`
	argIdx := 4

	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "opened":
		where += " AND s.first_opened_at IS NOT NULL"
	case "clicked":
		where += " AND s.first_clicked_at IS NOT NULL"
	case "bounced":
		where += " AND s.bounced_at IS NOT NULL"
	case "complained":
		where += " AND s.complained_at IS NOT NULL"
	case "notopened":
		where += " AND s.first_opened_at IS NULL"
	}

	search = strings.TrimSpace(search)
	if search != "" {
		where += fmt.Sprintf(" AND s.to_address ILIKE $%d ESCAPE '\\'", argIdx)
		args = append(args, "%"+escapeLikePattern(search)+"%")
	}

	return where, args
}

func escapeLikePattern(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}

func scanRecipientStat(rows *sql.Rows) (RecipientStat, error) {
	var stat RecipientStat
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
		&stat.EmailSendID, &stat.ToAddress, &stat.Status, &sentAt, &deliveredAt,
		&firstOpenedAt, &lastOpenedAt, &firstClickedAt, &lastClickedAt,
		&bouncedAt, &bounceType, &bounceSubtype, &complainedAt, &complaintType,
		&stat.OpenCount, &stat.ClickCount,
	); err != nil {
		return RecipientStat{}, err
	}
	stat.SentAt = timePtr(sentAt)
	stat.DeliveredAt = timePtr(deliveredAt)
	stat.FirstOpenedAt = timePtr(firstOpenedAt)
	stat.LastOpenedAt = timePtr(lastOpenedAt)
	stat.FirstClickedAt = timePtr(firstClickedAt)
	stat.LastClickedAt = timePtr(lastClickedAt)
	stat.BouncedAt = timePtr(bouncedAt)
	stat.BounceType = stringPtrFromNull(bounceType)
	stat.BounceSubtype = stringPtrFromNull(bounceSubtype)
	stat.ComplainedAt = timePtr(complainedAt)
	stat.ComplaintType = stringPtrFromNull(complaintType)
	return stat, nil
}

func percent(numerator int, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) * 100 / float64(denominator)
}

func timePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

func stringPtrFromNull(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func formatTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
