package models

import (
	"bttb/db"
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type EmailList struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	CreatedByID string    `json:"createdByUserId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`

	AddressCount  int `json:"addressCount"`
	CampaignCount int `json:"campaignCount"`
}

func ListEmailLists(ctx context.Context) ([]EmailList, error) {
	rows, err := db.DB.QueryContext(ctx, `
		SELECT
			l.id, l.name, l.description, l.created_by_user_id, l.created_at, l.updated_at,
			COALESCE(a.cnt, 0) AS address_count,
			COALESCE(c.cnt, 0) AS campaign_count
		FROM email_lists l
		LEFT JOIN (
			SELECT email_list_id, COUNT(*) AS cnt
			FROM email_list_addresses
			GROUP BY email_list_id
		) a ON a.email_list_id = l.id
		LEFT JOIN (
			SELECT email_list_id, COUNT(*) AS cnt
			FROM email_recipient_lists
			GROUP BY email_list_id
		) c ON c.email_list_id = l.id
		ORDER BY l.updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []EmailList{}
	for rows.Next() {
		var l EmailList
		var desc sql.NullString
		if err := rows.Scan(&l.ID, &l.Name, &desc, &l.CreatedByID, &l.CreatedAt, &l.UpdatedAt, &l.AddressCount, &l.CampaignCount); err != nil {
			return nil, err
		}
		if desc.Valid {
			v := desc.String
			l.Description = &v
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func GetEmailListByID(ctx context.Context, id string) (*EmailList, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT
			l.id, l.name, l.description, l.created_by_user_id, l.created_at, l.updated_at,
			(SELECT COUNT(*) FROM email_list_addresses a WHERE a.email_list_id = l.id) AS address_count,
			(SELECT COUNT(*) FROM email_recipient_lists c WHERE c.email_list_id = l.id) AS campaign_count
		FROM email_lists l
		WHERE l.id = $1
		LIMIT 1
	`, id)

	var l EmailList
	var desc sql.NullString
	if err := row.Scan(&l.ID, &l.Name, &desc, &l.CreatedByID, &l.CreatedAt, &l.UpdatedAt, &l.AddressCount, &l.CampaignCount); err != nil {
		return nil, err
	}
	if desc.Valid {
		v := desc.String
		l.Description = &v
	}
	return &l, nil
}

func CreateEmailList(ctx context.Context, createdByUserID string, name string, description *string) (*EmailList, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	var id string
	if err := db.DB.QueryRowContext(ctx, `
		INSERT INTO email_lists (name, description, created_by_user_id)
		VALUES ($1, $2, $3)
		RETURNING id
	`, name, description, createdByUserID).Scan(&id); err != nil {
		return nil, err
	}
	return GetEmailListByID(ctx, id)
}

func UpdateEmailList(ctx context.Context, id string, name *string, description *string) (*EmailList, error) {
	var nameParam sql.NullString
	if name != nil {
		v := strings.TrimSpace(*name)
		nameParam = sql.NullString{String: v, Valid: v != ""}
	}

	_, err := db.DB.ExecContext(ctx, `
		UPDATE email_lists
		SET name = COALESCE($1, name),
			description = $2,
			updated_at = NOW()
		WHERE id = $3
	`, nameParam, description, id)
	if err != nil {
		return nil, err
	}
	return GetEmailListByID(ctx, id)
}

func DeleteEmailList(ctx context.Context, id string) error {
	res, err := db.DB.ExecContext(ctx, `DELETE FROM email_lists WHERE id = $1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func ListEmailListAddresses(ctx context.Context, listID string, limit, offset int) ([]string, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := db.DB.QueryContext(ctx, `
		SELECT address
		FROM email_list_addresses
		WHERE email_list_id = $1
		ORDER BY address ASC
		LIMIT $2 OFFSET $3
	`, listID, limit, offset)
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
		out = append(out, a)
	}
	return out, rows.Err()
}

func AddEmailListAddresses(ctx context.Context, listID string, addresses []string) (added int, skipped int, err error) {
	normalized, err := NormalizeAndValidateEmails(addresses)
	if err != nil {
		return 0, 0, err
	}
	if len(normalized) == 0 {
		return 0, 0, nil
	}

	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	// Ensure list exists
	if _, err := GetEmailListByID(ctx, listID); err != nil {
		return 0, 0, err
	}

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO email_list_addresses (email_list_id, address) VALUES ($1, $2) ON CONFLICT DO NOTHING`)
	if err != nil {
		return 0, 0, err
	}
	defer stmt.Close()

	for _, a := range normalized {
		res, execErr := stmt.ExecContext(ctx, listID, a)
		if execErr != nil {
			return 0, 0, execErr
		}
		n, _ := res.RowsAffected()
		if n == 1 {
			added++
		} else {
			skipped++
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE email_lists SET updated_at = NOW() WHERE id = $1`, listID); err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return added, skipped, nil
}

func RemoveEmailListAddress(ctx context.Context, listID string, address string) error {
	address = strings.ToLower(strings.TrimSpace(address))
	if address == "" {
		return fmt.Errorf("address is required")
	}
	res, err := db.DB.ExecContext(ctx, `DELETE FROM email_list_addresses WHERE email_list_id = $1 AND address = $2`, listID, address)
	if err != nil {
		return err
	}
	_, _ = db.DB.ExecContext(ctx, `UPDATE email_lists SET updated_at = NOW() WHERE id = $1`, listID)
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
