package models

import (
	"bttb/db"
	"context"
	"database/sql"
	"time"
)

type EmailImage struct {
	ID         string    `json:"id"`
	URL        string    `json:"url"`
	StorageKey string    `json:"storageKey"`
	Filename   *string   `json:"filename,omitempty"`
	MimeType   *string   `json:"mimeType,omitempty"`
	ByteSize   *int      `json:"byteSize,omitempty"`
	UploadedBy *string   `json:"uploadedBy,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

func CreateEmailImage(ctx context.Context, url string, storageKey string, filename *string, mimeType *string, byteSize *int, uploadedBy *string) (*EmailImage, error) {
	row := db.DB.QueryRowContext(ctx, `
		INSERT INTO email_images (url, storage_key, filename, mime_type, byte_size, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at
	`, url, storageKey, filename, mimeType, byteSize, uploadedBy)

	var img EmailImage
	img.URL = url
	img.StorageKey = storageKey
	img.Filename = filename
	img.MimeType = mimeType
	img.ByteSize = byteSize
	img.UploadedBy = uploadedBy
	if err := row.Scan(&img.ID, &img.CreatedAt); err != nil {
		return nil, err
	}
	return &img, nil
}

func GetEmailImageByID(ctx context.Context, id string) (*EmailImage, error) {
	row := db.DB.QueryRowContext(ctx, `
		SELECT id, url, storage_key, filename, mime_type, byte_size, uploaded_by, created_at
		FROM email_images
		WHERE id = $1
		LIMIT 1
	`, id)

	var img EmailImage
	var filename sql.NullString
	var mime sql.NullString
	var byteSize sql.NullInt64
	var uploadedBy sql.NullString
	if err := row.Scan(&img.ID, &img.URL, &img.StorageKey, &filename, &mime, &byteSize, &uploadedBy, &img.CreatedAt); err != nil {
		return nil, err
	}
	if filename.Valid {
		v := filename.String
		img.Filename = &v
	}
	if mime.Valid {
		v := mime.String
		img.MimeType = &v
	}
	if byteSize.Valid {
		v := int(byteSize.Int64)
		img.ByteSize = &v
	}
	if uploadedBy.Valid {
		v := uploadedBy.String
		img.UploadedBy = &v
	}
	return &img, nil
}
