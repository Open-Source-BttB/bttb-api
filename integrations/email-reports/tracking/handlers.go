package tracking

import (
	"bttb/integrations/email-reports/ingest"
	"bttb/models"
	"bttb/utils"
	"database/sql"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	lru "github.com/hashicorp/golang-lru/v2"
)

type sendLookup struct {
	EmailSendID int64
	EmailID     string
}

const missingTrackedLinkHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Link unavailable</title>
  <style>
    body { font-family: system-ui, sans-serif; margin: 0; min-height: 100vh; display: grid; place-items: center; background: #f7f7f8; color: #1f2937; }
    main { max-width: 28rem; padding: 2rem; background: #fff; border-radius: 12px; box-shadow: 0 8px 24px rgba(15, 23, 42, 0.08); text-align: center; }
    h1 { font-size: 1.25rem; margin: 0 0 0.75rem; }
    p { margin: 0; line-height: 1.5; color: #4b5563; }
  </style>
</head>
<body>
  <main>
    <h1>This link is no longer available</h1>
    <p>The email link may have expired or been removed. Please open the latest email or visit the website directly.</p>
  </main>
</body>
</html>`

var (
	cacheOnce  sync.Once
	sendCache  *lru.Cache[string, sendLookup]
	linkCache  *lru.Cache[string, models.EmailTrackingLinkLookup]
	pixelBytes []byte
)

func OpenPixelHandler(c *gin.Context) {
	token := strings.TrimSpace(c.Param("token"))
	if _, err := uuid.Parse(token); err != nil {
		writePixel(c)
		return
	}

	lookup, err := getSendLookup(c, token)
	if err == nil {
		emailID := lookup.EmailID
		emailSendID := lookup.EmailSendID
		ip := strings.TrimSpace(c.ClientIP())
		userAgent := strings.TrimSpace(c.GetHeader("User-Agent"))
		ingest.Enqueue(ingest.Event{
			EventType:   ingest.EventTypeOpen,
			EmailSendID: &emailSendID,
			EmailID:     &emailID,
			UserAgent:   stringPtr(userAgent),
			IP:          stringPtr(ip),
			OccurredAt:  time.Now().UTC(),
		})
	}

	writePixel(c)
}

func ClickRedirectHandler(c *gin.Context) {
	token := strings.TrimSpace(c.Param("token"))
	if _, err := uuid.Parse(token); err != nil {
		respondMissingTrackedLink(c)
		return
	}

	linkID, err := strconv.Atoi(strings.TrimSpace(c.Param("linkId")))
	if err != nil || linkID < 1 {
		respondMissingTrackedLink(c)
		return
	}

	lookup, err := getTrackedLink(c, token, linkID)
	if err != nil {
		if err == sql.ErrNoRows {
			respondMissingTrackedLink(c)
			return
		}
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	emailID := lookup.EmailID
	emailSendID := lookup.EmailSendID
	ip := strings.TrimSpace(c.ClientIP())
	userAgent := strings.TrimSpace(c.GetHeader("User-Agent"))
	ingest.Enqueue(ingest.Event{
		EventType:   ingest.EventTypeClick,
		EmailSendID: &emailSendID,
		EmailID:     &emailID,
		LinkID:      &linkID,
		UserAgent:   stringPtr(userAgent),
		IP:          stringPtr(ip),
		OccurredAt:  time.Now().UTC(),
	})

	redirectURL := lookup.URL
	if lookup.IsAuth && lookup.Hash != nil && *lookup.Hash != "" {
		appURLAPI := strings.TrimRight(strings.TrimSpace(utils.GetEnv("APP_URL_API", "")), "/")
		if appURLAPI != "" {
			redirectURL = utils.GenerateMagicLinkWithRedirect(*lookup.Hash, appURLAPI, lookup.URL)
		}
	}
	c.Redirect(http.StatusFound, redirectURL)
}

func respondMissingTrackedLink(c *gin.Context) {
	webURL := strings.TrimRight(strings.TrimSpace(utils.GetEnv("APP_URL_WEB", "")), "/")
	if webURL != "" {
		c.Redirect(http.StatusFound, webURL+"?email_link=unavailable")
		return
	}
	c.Data(http.StatusNotFound, "text/html; charset=utf-8", []byte(missingTrackedLinkHTML))
}

func writePixel(c *gin.Context) {
	initCaches()
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	c.Data(http.StatusOK, "image/gif", pixelBytes)
}

func getSendLookup(c *gin.Context, token string) (sendLookup, error) {
	initCaches()
	if value, ok := sendCache.Get(token); ok {
		return value, nil
	}

	send, err := models.LookupEmailSendByTrackingToken(c.Request.Context(), token)
	if err != nil {
		return sendLookup{}, err
	}

	value := sendLookup{
		EmailSendID: send.ID,
		EmailID:     send.EmailID,
	}
	sendCache.Add(token, value)
	return value, nil
}

func getTrackedLink(c *gin.Context, token string, linkID int) (models.EmailTrackingLinkLookup, error) {
	initCaches()
	cacheKey := token + ":" + strconv.Itoa(linkID)
	if value, ok := linkCache.Get(cacheKey); ok {
		return value, nil
	}

	lookup, err := models.LookupTrackedEmailLink(c.Request.Context(), token, linkID)
	if err != nil {
		return models.EmailTrackingLinkLookup{}, err
	}
	linkCache.Add(cacheKey, *lookup)
	return *lookup, nil
}

func initCaches() {
	cacheOnce.Do(func() {
		size := utils.GetEnvAsInt("EMAIL_TRACKING_LRU_SIZE", 50000)
		if size < 1 {
			size = 50000
		}
		sendCache, _ = lru.New[string, sendLookup](size)
		linkCache, _ = lru.New[string, models.EmailTrackingLinkLookup](size)
		pixelBytes, _ = base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==")
	})
}

func stringPtr(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}
