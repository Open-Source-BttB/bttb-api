package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type EmailHash struct {
	ID                  int             `json:"id" example:"1"`
	Email               string          `json:"email" binding:"required" example:"user@example.com"`
	Hash                string          `json:"hash" binding:"required" example:"asdzxczq231zxcasda"`
	ExpiresAt           time.Time       `json:"expires_at" binding:"required" example:"2023-01-01T00:00:00Z"`
	CreatedAt           time.Time       `json:"created_at" example:"2023-01-01T00:00:00Z"`
	AcquisitionSource   *string         `json:"acquisition_source,omitempty"`
	AcquisitionMetadata json.RawMessage `json:"acquisition_metadata,omitempty"`
}

// Save saves an email hash
// @param eh *EmailHash
// @return An error if the email hash is not saved
func (eh *EmailHash) Save() error {
	var source interface{}
	if eh.AcquisitionSource != nil && strings.TrimSpace(*eh.AcquisitionSource) != "" {
		source = strings.TrimSpace(*eh.AcquisitionSource)
	}

	var metadata interface{}
	if len(eh.AcquisitionMetadata) > 0 {
		metadata = eh.AcquisitionMetadata
	}

	query := `
		INSERT INTO email_hashes (email, hash, expires_at, acquisition_source, acquisition_metadata)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING hash
	`
	stmt, err := db.DB.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	err = stmt.QueryRow(strings.ToLower(eh.Email), eh.Hash, eh.ExpiresAt, source, metadata).Scan(&eh.Hash)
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
func GetNonExpiredEmailHash(hash string) (*EmailHash, error) {
	query := `
		SELECT email, acquisition_source, acquisition_metadata
		FROM email_hashes
		WHERE hash = $1 AND expires_at > NOW()
	`
	row := db.DB.QueryRow(query, hash)
	var email string
	var source sql.NullString
	var metadata []byte
	err := row.Scan(&email, &source, &metadata)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("session expired")
		}
		return nil, errors.New("server-error-01")
	}

	result := &EmailHash{
		Email: strings.ToLower(email),
	}
	if source.Valid && strings.TrimSpace(source.String) != "" {
		normalized := strings.TrimSpace(source.String)
		result.AcquisitionSource = &normalized
	}
	if len(metadata) > 0 {
		result.AcquisitionMetadata = json.RawMessage(metadata)
	}
	return result, nil
}

// GetEmailByNonExpiredHash gets an email by a non-expired hash
// @param hash string
// @return The email
// @return An error if the email is not found or the hash is expired
func GetEmailByNonExpiredHash(hash string) (string, error) {
	emailHash, err := GetNonExpiredEmailHash(hash)
	if err != nil {
		return "", err
	}
	return emailHash.Email, nil
}
