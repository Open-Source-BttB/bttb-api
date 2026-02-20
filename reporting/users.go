package reporting

import (
	"context"
	"database/sql"

	"bttb/db"
)

// ListAllUsers returns confirmed users only (confirmed_at IS NOT NULL).
func ListAllUsers(ctx context.Context) ([]UserID, error) {
	return listAllUsersWithFilter(ctx, false)
}

// ListAllUsersIncludingUnconfirmed returns all users including those with confirmed_at NULL.
func ListAllUsersIncludingUnconfirmed(ctx context.Context) ([]UserID, error) {
	return listAllUsersWithFilter(ctx, true)
}

func listAllUsersWithFilter(ctx context.Context, includeUnconfirmed bool) ([]UserID, error) {
	if db.DB == nil {
		return nil, sql.ErrConnDone
	}

	confirmedClause := ""
	if !includeUnconfirmed {
		confirmedClause = " WHERE confirmed_at IS NOT NULL"
	}
	rows, err := db.DB.QueryContext(
		ctx,
		`SELECT id
		FROM users`+confirmedClause+`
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
