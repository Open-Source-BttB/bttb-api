package models

import (
	"bttb-ai/db"
	"time"
)

type User struct {
	ID        string     `json:"id" example:"1"`                                      // Unique identifier for the user
	Email     string     `json:"email" example:"user@example.com"`                    // Email of the user
	FirstName string     `json:"first_name" example:"John"`                           // First name of the user
	LastName  string     `json:"last_name" example:"Doe"`                             // Last name of the user
	CreatedAt time.Time  `json:"created_at" example:"2023-01-01T00:00:00Z"`           // Creation timestamp
	UpdatedAt time.Time  `json:"updated_at" example:"2023-01-01T00:00:00Z"`           // Update timestamp
	LastLogin *time.Time `json:"last_login,omitempty" example:"2023-01-01T00:00:00Z"` // Last login timestamp
	// Role      UserRoleData `json:"role"`                                                // Role of the user (admin, user)
}

// Save saves a user
// @param user *User
// @return An error if the user is not saved
func (u *User) Save() error {
	query := `
		INSERT INTO users (email, first_name, last_name)
		VALUES ($1, $2, $3)
		RETURNING id
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	err = stmt.QueryRow(u.Email, u.FirstName, u.LastName).Scan(&u.ID)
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
			email = $1, 
			first_name = $2, 
			last_name = $3, 
			last_login = $4 
		WHERE id = $5
		RETURNING id
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	err = stmt.QueryRow(u.Email, u.FirstName, u.LastName, u.LastLogin, u.ID).Scan(&u.ID)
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
		SELECT * FROM users WHERE email = $1
	`
	row := db.DB.QueryRow(query, email)
	var user User
	err := row.Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.CreatedAt, &user.UpdatedAt, &user.LastLogin)
	if err != nil {
		return nil, err
	}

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
