package routes

import (
	"bttb/models"
	"bttb/utils/storage"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var (
	allowedEmailImageTypes = map[string]struct{}{
		"image/jpeg":    {},
		"image/png":     {},
		"image/gif":     {},
		"image/webp":    {},
		"image/svg+xml": {},
	}
	safeFilenameRegex = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

func uploadEmailImage(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	f, fh, err := getMultipartFile(c, "image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing or invalid image field"})
		return
	}
	defer f.Close()

	ct := strings.TrimSpace(fh.Header.Get("Content-Type"))
	if ct == "" {
		ct = "application/octet-stream"
	}
	if _, ok := allowedEmailImageTypes[ct]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported image type"})
		return
	}

	const maxBytes int64 = 5 * 1024 * 1024
	if fh.Size > maxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image too large"})
		return
	}

	// Build key
	now := time.Now().UTC()
	ext := path.Ext(fh.Filename)
	base := strings.TrimSuffix(fh.Filename, ext)
	base = safeFilenameRegex.ReplaceAllString(base, "")
	if base == "" {
		base = "image"
	}
	safeName := base + ext
	// Key is relative; uploader may prepend a configured prefix (e.g. "emails/") for shared buckets.
	key := fmt.Sprintf("%04d/%02d/%s-%s", now.Year(), int(now.Month()), uuid.NewString(), safeName)

	uploader := storage.NewS3PublicUploaderFromEnv()
	publicURL, storageKey, err := uploader.UploadPublicObject(c.Request.Context(), key, ct, f, fh.Size)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	filename := safeName
	mime := ct
	size := int(fh.Size)
	createdBy := userID
	img, err := models.CreateEmailImage(c.Request.Context(), publicURL, storageKey, &filename, &mime, &size, &createdBy)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	// API contract expects: { url, filename }
	c.JSON(http.StatusOK, gin.H{"url": img.URL, "filename": filename})
}

func getMultipartFile(c *gin.Context, field string) (io.ReadCloser, *multipart.FileHeader, error) {
	fh, err := c.FormFile(field)
	if err != nil {
		return nil, nil, err
	}
	f, err := fh.Open()
	if err != nil {
		return nil, nil, err
	}
	return f, fh, nil
}
