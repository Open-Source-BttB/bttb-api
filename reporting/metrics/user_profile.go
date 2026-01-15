package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"

	"github.com/lib/pq"
)

const UserProfileMetricKey = "user_profile"

type UserProfileMetric struct{}

func NewUserProfileMetric() *UserProfileMetric {
	return &UserProfileMetric{}
}

func (m *UserProfileMetric) Key() string {
	return UserProfileMetricKey
}

func (m *UserProfileMetric) Columns() []reporting.Column {
	return []reporting.Column{
		{Key: "user_id", Label: "User ID", Type: reporting.ColumnTypeString},
		{Key: "user_email", Label: "User Email", Type: reporting.ColumnTypeString},
		{Key: "user_first_name", Label: "User F. Name", Type: reporting.ColumnTypeString},
		{Key: "user_last_name", Label: "User L. Name", Type: reporting.ColumnTypeString},
		{Key: "user_signup_date", Label: "User Signup Date", Type: reporting.ColumnTypeDate},
	}
}

func (m *UserProfileMetric) Compute(ctx context.Context, users []reporting.UserID) (reporting.MetricResult, error) {
	result := reporting.MetricResult{}
	if len(users) == 0 {
		return result, nil
	}

	conn, err := getDB()
	if err != nil {
		return nil, err
	}

	rows, err := conn.QueryContext(
		ctx,
		`SELECT id, email, first_name, last_name, created_at
		FROM users
		WHERE id = ANY($1)`,
		pq.Array(toUserIDs(users)),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id        string
			email     string
			firstName sql.NullString
			lastName  sql.NullString
			createdAt sql.NullTime
		)

		if err := rows.Scan(&id, &email, &firstName, &lastName, &createdAt); err != nil {
			return nil, err
		}

		data := map[string]any{
			"user_id":    id,
			"user_email": email,
		}
		if firstName.Valid {
			data["user_first_name"] = firstName.String
		}
		if lastName.Valid {
			data["user_last_name"] = lastName.String
		}
		if createdAt.Valid {
			data["user_signup_date"] = createdAt.Time
		}

		result[reporting.UserID(id)] = data
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func init() {
	_ = reporting.RegisterMetric(NewUserProfileMetric())
}
