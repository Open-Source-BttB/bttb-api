package reporting

import (
	"context"
	"database/sql"

	"bttb/db"
)

func ListUserRegistrations(ctx context.Context, conn *sql.DB, period Period) ([]UserContext, error) {
	if conn == nil {
		conn = db.DB
	}
	if conn == nil {
		return nil, ErrDatabaseNil
	}

	startUTC, endUTC, _, err := period.BoundsUTC()
	if err != nil {
		return nil, err
	}

	query := `
		SELECT id, email, first_name, last_name, created_at
		FROM users
		WHERE created_at >= $1 AND created_at <= $2
		ORDER BY created_at DESC
	`

	rows, err := conn.QueryContext(ctx, query, startUTC, endUTC)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []UserContext{}
	for rows.Next() {
		var user UserContext
		var firstName, lastName sql.NullString

		if err := rows.Scan(&user.ID, &user.Email, &firstName, &lastName, &user.SignupAt); err != nil {
			return nil, err
		}

		if firstName.Valid {
			user.FirstName = firstName.String
		}
		if lastName.Valid {
			user.LastName = lastName.String
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}
