package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type User struct {
	ID                  string          `json:"id" example:"81102372-664c-4029-8462-568b63162111"`   // Unique identifier for the user
	Email               string          `json:"email" example:"user@example.com"`                    // Email of the user
	FirstName           string          `json:"first_name" example:"John"`                           // First name of the user
	LastName            string          `json:"last_name" example:"Doe"`                             // Last name of the user
	Age                 *int            `json:"age" example:"25"`                                    // Age of the user
	Sex                 *string         `json:"sex" example:"male"`                                  // Sex of the user
	AcquisitionSource   *string         `json:"acquisition_source,omitempty"`                        // First-touch acquisition source
	AcquisitionMetadata json.RawMessage `json:"acquisition_metadata,omitempty"`                      // First-touch acquisition metadata
	CreatedAt           time.Time       `json:"created_at" example:"2023-01-01T00:00:00Z"`           // Creation timestamp
	UpdatedAt           time.Time       `json:"updated_at" example:"2023-01-01T00:00:00Z"`           // Update timestamp
	LastLogin           *time.Time      `json:"last_login,omitempty" example:"2023-01-01T00:00:00Z"` // Last login timestamp
	ConfirmedAt         *time.Time      `json:"confirmed_at,omitempty" example:"2023-01-01T00:00:00Z"`
	// Role      UserRoleData `json:"role"`                                                // Role of the user (admin, user)
	Preferences []UserPreference `json:"preferences"`
}

// Save saves a user
// @param user *User
// @return An error if the user is not saved
func (u *User) Save() error {
	if err := u.normalizeAndValidateEmail(); err != nil {
		return err
	}

	var metadata interface{}
	if len(u.AcquisitionMetadata) > 0 {
		metadata = u.AcquisitionMetadata
	}

	query := `
		INSERT INTO users (email, first_name, last_name, age, sex, acquisition_source, acquisition_metadata, confirmed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	err = stmt.QueryRow(u.Email, u.FirstName, u.LastName, u.Age, u.Sex, u.AcquisitionSource, metadata, u.ConfirmedAt).Scan(&u.ID)
	if err != nil {
		return err
	}
	return nil
}

// Update updates a user
// @param user *User
// @return An error if the user is not updated
func (u *User) Update() error {
	query := `
		UPDATE users 
		SET 
			first_name = $1, 
			last_name = $2, 
			age = $3,
			sex = $4,
			last_login = $5,
			confirmed_at = COALESCE($6, confirmed_at),
			updated_at = NOW()
		WHERE id = $7
		RETURNING id, updated_at
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	err = stmt.QueryRow(u.FirstName, u.LastName, u.Age, u.Sex, u.LastLogin, u.ConfirmedAt, u.ID).Scan(&u.ID, &u.UpdatedAt)
	if err != nil {
		return err
	}
	return nil
}

// GetUserByEmail gets a user by email
// @param email string
// @return The user
// @return An error if the user is not found
func GetUserByEmail(email string) (*User, error) {
	query := `
		SELECT 
			id, email, first_name, last_name, age, sex, acquisition_source, acquisition_metadata, created_at, updated_at, last_login, confirmed_at
		FROM users 
		WHERE email = $1
	`
	row := db.DB.QueryRow(query, email)
	var user User
	var source sql.NullString
	var metadata []byte
	err := row.Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.Age, &user.Sex, &source, &metadata, &user.CreatedAt, &user.UpdatedAt, &user.LastLogin, &user.ConfirmedAt)
	if err != nil {
		return nil, err
	}
	setUserAcquisition(&user, source, metadata)

	return &user, nil
}

// GetUserById gets a user by ID
// @param id string
// @return The user
// @return An error if the user is not found
func GetUserById(id string) (*User, error) {
	query := `
		SELECT 
			id, email, first_name, last_name, age, sex, acquisition_source, acquisition_metadata, created_at, updated_at, last_login, confirmed_at 
		FROM users 
		WHERE id = $1
	`
	row := db.DB.QueryRow(query, id)
	var user User
	var source sql.NullString
	var metadata []byte
	err := row.Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.Age, &user.Sex, &source, &metadata, &user.CreatedAt, &user.UpdatedAt, &user.LastLogin, &user.ConfirmedAt)
	if err != nil {
		return nil, err
	}
	setUserAcquisition(&user, source, metadata)
	return &user, nil
}

// UpdateLastLogin updates the last_login timestamp for a user
// @param userID string
// @return An error if the last login is not updated
func UpdateLastLogin(userID string) error {
	query := `
		UPDATE users
		SET last_login = NOW()
		WHERE id = $1
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	err = stmt.QueryRow(userID).Scan(&userID)
	if err != nil {
		return err
	}
	return nil
}

// ListAllUsers gets all confirmed users from the database (confirmed_at IS NOT NULL).
// Use ListAllUsersIncludingUnconfirmed to include unconfirmed users.
func ListAllUsers() ([]User, error) {
	return listUsersWithFilter(false)
}

// ListAllUsersIncludingUnconfirmed gets all users including those with confirmed_at NULL.
func ListAllUsersIncludingUnconfirmed() ([]User, error) {
	return listUsersWithFilter(true)
}

func listUsersWithFilter(includeUnconfirmed bool) ([]User, error) {
	query := `
		SELECT
			id, email, first_name, last_name, age, sex, acquisition_source, acquisition_metadata, created_at, updated_at, last_login, confirmed_at
		FROM users
		WHERE (1=1)` + listUsersConfirmedClause(includeUnconfirmed) + `
		ORDER BY created_at DESC
	`
	rows, err := db.DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var user User
		var source sql.NullString
		var metadata []byte
		err := rows.Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.Age, &user.Sex, &source, &metadata, &user.CreatedAt, &user.UpdatedAt, &user.LastLogin, &user.ConfirmedAt)
		if err != nil {
			return nil, err
		}
		setUserAcquisition(&user, source, metadata)
		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}

// listUsersConfirmedClause returns empty string if includeUnconfirmed, else " AND confirmed_at IS NOT NULL".
func listUsersConfirmedClause(includeUnconfirmed bool) string {
	if includeUnconfirmed {
		return ""
	}
	return " AND confirmed_at IS NOT NULL"
}

// ListUsersBatch gets confirmed users in a paginated batch (confirmed_at IS NOT NULL).
// Use ListUsersBatchIncludingUnconfirmed to include unconfirmed users.
func ListUsersBatch(limit int, offset int) ([]User, error) {
	return listUsersBatchWithFilter(limit, offset, false)
}

// ListUsersBatchIncludingUnconfirmed gets users in a paginated batch including confirmed_at NULL.
func ListUsersBatchIncludingUnconfirmed(limit int, offset int) ([]User, error) {
	return listUsersBatchWithFilter(limit, offset, true)
}

func listUsersBatchWithFilter(limit int, offset int, includeUnconfirmed bool) ([]User, error) {
	if limit <= 0 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}

	query := `
		SELECT
			id, email, first_name, last_name, age, sex, acquisition_source, acquisition_metadata, created_at, updated_at, last_login, confirmed_at
		FROM users
		WHERE (1=1)` + listUsersConfirmedClause(includeUnconfirmed) + `
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`
	rows, err := db.DB.Query(query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var user User
		var source sql.NullString
		var metadata []byte
		err := rows.Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.Age, &user.Sex, &source, &metadata, &user.CreatedAt, &user.UpdatedAt, &user.LastLogin, &user.ConfirmedAt)
		if err != nil {
			return nil, err
		}
		setUserAcquisition(&user, source, metadata)
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}

func setUserAcquisition(user *User, source sql.NullString, metadata []byte) {
	if source.Valid {
		sourceValue := source.String
		user.AcquisitionSource = &sourceValue
	}
	if len(metadata) > 0 {
		user.AcquisitionMetadata = json.RawMessage(metadata)
	}
}

func (u *User) normalizeAndValidateEmail() error {
	u.Email = strings.TrimSpace(strings.ToLower(u.Email))
	if u.Email == "" {
		return errors.New("email cannot be empty")
	}
	return nil
}

// MarkUserConfirmed sets confirmed_at to NOW() if it is currently NULL.
func MarkUserConfirmed(userID string) error {
	_, err := db.DB.Exec(`
		UPDATE users
		SET confirmed_at = COALESCE(confirmed_at, NOW())
		WHERE id = $1
	`, userID)
	return err
}
