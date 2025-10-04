package models

import (
	"bttb-ai/db"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type EmailHash struct {
	ID        int       `json:"id" example:"1"`
	Email     string    `json:"email" binding:"required" example:"user@example.com"`
	Hash      string    `json:"hash" binding:"required" example:"asdzxczq231zxcasda"`
	ExpiresAt time.Time `json:"expires_at" binding:"required" example:"2023-01-01T00:00:00Z"`
	CreatedAt time.Time `json:"created_at" example:"2023-01-01T00:00:00Z"`
}

// Save saves an email hash
// @param eh *EmailHash
// @return An error if the email hash is not saved
func (eh *EmailHash) Save() error {
	query := `
		INSERT INTO email_hashes (email, hash, expires_at)
		VALUES ($1, $2, $3)
		RETURNING hash
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	err = stmt.QueryRow(strings.ToLower(eh.Email), eh.Hash, eh.ExpiresAt).Scan(&eh.Hash)
	if err != nil {
		return err
	}

	return nil
}

// GetEmailHashByEmail gets an email hash by email
// @param email string
// @return The email hash
// @return An error if the email hash is not found
// func GetEmailHashByEmail(email string) (*EmailHash, error) {
// 	query := `
// 		SELECT * FROM email_hashes WHERE email = $1
// 	`
// 	row := db.DB.QueryRow(query, email)
// 	var eh EmailHash
// 	err := row.Scan(&eh.ID, &eh.Email, &eh.Hash, &eh.ExpiresAt, &eh.CreatedAt)
// 	if err != nil {
// 		if err == sql.ErrNoRows {
// 			return nil, nil
// 		}
// 		return nil, err
// 	}
// 	eh.Email = strings.ToLower(eh.Email)
// 	return &eh, nil
// }

// GetEmailByNonExpiredHash gets an email by a non-expired hash
// @param hash string
// @return The email
// @return An error if the email is not found or the hash is expired
func GetEmailByNonExpiredHash(hash string) (string, error) {
	query := `
		SELECT email FROM email_hashes WHERE hash = $1 AND expires_at > NOW()
	`
	row := db.DB.QueryRow(query, hash)
	var email string
	err := row.Scan(&email)

	if err != nil {
		if err == sql.ErrNoRows {
			return "", errors.New("session expired")
		}
		return "", errors.New("server-error-01")
	}
	return strings.ToLower(email), nil
}
