package reporting

import (
	"context"
	"database/sql"

	"bttb/db"
)

func ListUserRegistrations(ctx context.Context, period Period) ([]UserID, error) {
	if db.DB == nil {
		return nil, sql.ErrConnDone
	}

	startUTC, endUTC, _, err := period.BoundsUTC()
	if err != nil {
		return nil, err
	}

	rows, err := db.DB.QueryContext(
		ctx,
		`SELECT id
		FROM users
		WHERE created_at >= $1 AND created_at <= $2
		ORDER BY created_at DESC`,
		startUTC,
		endUTC,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []UserID{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		users = append(users, UserID(id))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}

func ListAllUsers(ctx context.Context) ([]UserID, error) {
	if db.DB == nil {
		return nil, sql.ErrConnDone
	}

	rows, err := db.DB.QueryContext(
		ctx,
		`SELECT id
		FROM users
		ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []UserID{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		users = append(users, UserID(id))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}
