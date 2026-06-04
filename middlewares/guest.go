package middlewares

import (
	"bttb/models"
	"bttb/utils"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	GuestIDKey        = "guest_id"
	GuestSessionKey   = "guest_session"
	GuestRemainingKey = "guest_remaining_exchanges"
)

// GuestSession ensures every public request has a valid guest session and token cookie.
// Reuses the existing DB row when the guest_token cookie is present (even if JWT exp passed).
// A new row is created only when there is no valid token or the session was purged/deleted.
// Logged-in users (access_token cookie or Bearer JWT) skip guest session creation and trial IP limits.
func GuestSession(c *gin.Context) {
	if TryAuthenticateOptional(c) {
		c.Next()
		return
	}

	ip := c.ClientIP()
	token := extractGuestToken(c)

	if token != "" {
		if payload, err := utils.ParseGuestToken(token); err == nil {
			if attachExistingGuestSession(c, payload.GuestID) {
				return
			}
		}
	}

	session, err := models.CreateGuestSession(ip)
	if err != nil {
		if errors.Is(err, models.ErrGuestIPSessionLimit) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":   "trial_limit_reached",
				"message": "Too many trial sessions from this network. Create an account to continue.",
			})
			return
		}
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to start guest session"})
		return
	}

	if err := setGuestSessionCookie(c, session); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to issue guest token"})
		return
	}

	attachGuestContext(c, session)
	c.Next()
}

// attachExistingGuestSession loads the session, applies daily quota reset, renews TTL, refreshes cookie.
// Returns true if the request was handled (Next called or aborted).
func attachExistingGuestSession(c *gin.Context, sessionID string) bool {
	session, err := models.GetGuestSessionByID(sessionID)
	if err == sql.ErrNoRows {
		return false
	}
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to load guest session"})
		return true
	}

	session, err = models.MaybeResetGuestDailyUsage(session.ID)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to load guest session"})
		return true
	}

	session, err = models.RenewGuestSession(session.ID)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to load guest session"})
		return true
	}

	if err := setGuestSessionCookie(c, session); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to issue guest token"})
		return true
	}

	attachGuestContext(c, session)
	c.Next()
	return true
}

func setGuestSessionCookie(c *gin.Context, session *models.GuestSession) error {
	signed, err := utils.GenerateGuestToken(session.ID, session.ExpiresAt)
	if err != nil {
		return err
	}
	utils.SetCookie(c, models.GuestTokenCookie(), signed, int(models.GuestSessionTTL().Seconds()))
	return nil
}

// RefreshGuestSessionUsage reloads the session and applies the UTC daily quota reset.
func RefreshGuestSessionUsage(sessionID string) (*models.GuestSession, error) {
	fresh, err := models.GetGuestSessionByID(sessionID)
	if err != nil {
		return nil, err
	}
	return models.MaybeResetGuestDailyUsage(fresh.ID)
}

// EnsureGuestTrialCapacity aborts with 429 when the session cannot accept another exchange.
// Returns the refreshed session and true when the caller may proceed.
func EnsureGuestTrialCapacity(c *gin.Context, sessionID string) (*models.GuestSession, bool) {
	fresh, err := RefreshGuestSessionUsage(sessionID)
	if err != nil {
		if err == sql.ErrNoRows {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Guest session not found"})
			return nil, false
		}
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to load guest session"})
		return nil, false
	}

	maxExchanges := models.GuestMaxExchanges()
	maxTokens := models.GuestMaxTokens()

	if fresh.ExchangeCount >= maxExchanges {
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
			"error":   "trial_limit_reached",
			"message": "You've reached the trial message limit. Create an account to continue.",
			"limit":   "exchanges",
		})
		return nil, false
	}
	if fresh.TokensUsed >= maxTokens {
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
			"error":   "trial_limit_reached",
			"message": "You've reached the trial token limit. Create an account to continue.",
			"limit":   "tokens",
		})
		return nil, false
	}

	SetGuestRemainingHeaders(c, fresh)
	c.Set(GuestSessionKey, fresh)
	return fresh, true
}

// SetGuestRemainingHeaders sets X-Guest-Remaining from the session's current daily usage.
func SetGuestRemainingHeaders(c *gin.Context, fresh *models.GuestSession) {
	maxExchanges := models.GuestMaxExchanges()
	remaining := maxExchanges - fresh.ExchangeCount
	if remaining < 0 {
		remaining = 0
	}
	c.Header("X-Guest-Remaining", strconv.Itoa(remaining))
	c.Set(GuestRemainingKey, remaining)
}

// GuestThrottle blocks chat when per-session exchange or token limits are exceeded.
func GuestThrottle(c *gin.Context) {
	if hasAuthenticatedUser(c) {
		c.Next()
		return
	}

	sessionValue, ok := c.Get(GuestSessionKey)
	if !ok {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Guest session missing"})
		return
	}
	session, ok := sessionValue.(*models.GuestSession)
	if !ok || session == nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Invalid guest session"})
		return
	}

	if _, ok := EnsureGuestTrialCapacity(c, session.ID); !ok {
		return
	}
	c.Next()
}

func hasAuthenticatedUser(c *gin.Context) bool {
	v, ok := c.Get("user_id")
	if !ok {
		return false
	}
	id, ok := v.(string)
	return ok && strings.TrimSpace(id) != ""
}

func attachGuestContext(c *gin.Context, session *models.GuestSession) {
	c.Set(GuestIDKey, session.ID)
	c.Set(GuestSessionKey, session)
}

func extractGuestToken(c *gin.Context) string {
	var raw string
	if cookie, err := c.Cookie(models.GuestTokenCookie()); err == nil && strings.TrimSpace(cookie) != "" {
		raw = strings.TrimSpace(cookie)
	} else {
		auth := strings.TrimSpace(c.GetHeader("Authorization"))
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			bearer := strings.TrimSpace(auth[7:])
			// Prefer access JWT over guest token when both could be sent as Bearer.
			if userID, err := utils.VerifyToken(bearer); err == nil && userID != "" {
				return ""
			}
			raw = bearer
		}
	}
	if raw == "" {
		return ""
	}
	if decoded, err := url.QueryUnescape(raw); err == nil {
		raw = decoded
	}
	return raw
}
