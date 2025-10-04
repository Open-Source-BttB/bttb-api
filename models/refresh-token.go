package models

import (
	"bttb-ai/db"
	"time"
)

type RefreshToken struct {
	ID        int       `json:"id" example:"1"`
	UserID    string    `json:"user_id" binding:"required" example:"1"`
	Token     string    `json:"token" binding:"required" example:"1234567890"`
	ExpiresAt time.Time `json:"expires_at" binding:"required" example:"2023-01-01T00:00:00Z"`
	Revoked   bool      `json:"revoked" example:"false"`
	CreatedAt time.Time `json:"created_at" example:"2023-01-01T00:00:00Z"`
}

// Save saves a refresh token
// @param rt *RefreshToken
// @return An error if the refresh token is not saved
func (rt *RefreshToken) Save() error {
	query := `
		INSERT INTO refresh_tokens (user_id, token, expires_at)
		VALUES ($1, $2, $3)
		RETURNING id
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	err = stmt.QueryRow(rt.UserID, rt.Token, rt.ExpiresAt).Scan(&rt.ID)
	if err != nil {
		return err
	}
	return nil
}

// Update updates a refresh token
// @param rt *RefreshToken
// @return An error if the refresh token is not updated
func (rt *RefreshToken) Revoke() error {
	query := `
		UPDATE refresh_tokens 
		SET revoked = true
		WHERE id = $1
	`

	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	_, err = stmt.Exec(rt.ID)
	if err != nil {
		return err
	}
	return nil
}

// RefreshTokenValid checks if a refresh token is valid
// @param token string
// @return The refresh token
// @return true if the token is valid, false otherwise
// @return An error if the token is invalid
func GetValidRefreshToken(token string) *RefreshToken {
	query := `
		SELECT * FROM refresh_tokens 
		WHERE token = $1 
		AND expires_at > NOW()
		AND revoked = FALSE
	`
	row := db.DB.QueryRow(query, token)

	var rt RefreshToken
	err := row.Scan(&rt.ID, &rt.UserID, &rt.Token, &rt.ExpiresAt, &rt.Revoked, &rt.CreatedAt)
	if err != nil {
		return nil
	}
	return &rt
}
