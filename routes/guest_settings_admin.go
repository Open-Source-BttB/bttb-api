package routes

import (
	"errors"
	"net/http"
	"strings"

	"bttb/models"

	"github.com/gin-gonic/gin"
)

type guestSessionSettingsRequest struct {
	TokenCookie      string `json:"token_cookie"`
	MaxExchanges     int    `json:"max_exchanges"`
	MaxTokens        int    `json:"max_tokens"`
	MaxOutputTokens  int    `json:"max_output_tokens"`
	MaxSessionsPerIP int    `json:"max_sessions_per_ip"`
	SessionTTLHours  int    `json:"session_ttl_hours"`
	PurgeAfterHours  int    `json:"purge_after_hours"`
}

type patchGuestSessionSettingsRequest struct {
	TokenCookie      *string `json:"token_cookie"`
	MaxExchanges     *int    `json:"max_exchanges"`
	MaxTokens        *int    `json:"max_tokens"`
	MaxOutputTokens  *int    `json:"max_output_tokens"`
	MaxSessionsPerIP *int    `json:"max_sessions_per_ip"`
	SessionTTLHours  *int    `json:"session_ttl_hours"`
	PurgeAfterHours  *int    `json:"purge_after_hours"`
}

func registerGuestSessionSettingsAdminRoutes(admin *gin.RouterGroup) {
	admin.GET("/guest-session-settings", getGuestSessionSettings)
	admin.PUT("/guest-session-settings", putGuestSessionSettings)
	admin.PATCH("/guest-session-settings", patchGuestSessionSettings)
}

func getGuestSessionSettings(c *gin.Context) {
	settings, err := models.GetGuestSessionSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load guest session settings"})
		return
	}
	c.JSON(http.StatusOK, settings)
}

func putGuestSessionSettings(c *gin.Context) {
	var req guestSessionSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	settings, err := models.ReplaceGuestSessionSettings(guestSessionSettingsFromRequest(req))
	if err != nil {
		respondGuestSessionSettingsError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func patchGuestSessionSettings(c *gin.Context) {
	var req patchGuestSessionSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if req.TokenCookie == nil && req.MaxExchanges == nil && req.MaxTokens == nil &&
		req.MaxOutputTokens == nil && req.MaxSessionsPerIP == nil && req.SessionTTLHours == nil &&
		req.PurgeAfterHours == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No fields to update"})
		return
	}

	settings, err := models.PatchGuestSessionSettings(models.GuestSessionSettingsUpdate{
		TokenCookie:      req.TokenCookie,
		MaxExchanges:     req.MaxExchanges,
		MaxTokens:        req.MaxTokens,
		MaxOutputTokens:  req.MaxOutputTokens,
		MaxSessionsPerIP: req.MaxSessionsPerIP,
		SessionTTLHours:  req.SessionTTLHours,
		PurgeAfterHours:  req.PurgeAfterHours,
	})
	if err != nil {
		respondGuestSessionSettingsError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func guestSessionSettingsFromRequest(req guestSessionSettingsRequest) models.GuestSessionSettings {
	return models.GuestSessionSettings{
		TokenCookie:      strings.TrimSpace(req.TokenCookie),
		MaxExchanges:     req.MaxExchanges,
		MaxTokens:        req.MaxTokens,
		MaxOutputTokens:  req.MaxOutputTokens,
		MaxSessionsPerIP: req.MaxSessionsPerIP,
		SessionTTLHours:  req.SessionTTLHours,
		PurgeAfterHours:  req.PurgeAfterHours,
	}
}

func respondGuestSessionSettingsError(c *gin.Context, err error) {
	if errors.Is(err, models.ErrGuestSessionSettingsInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid guest session settings",
			"hint":  "token_cookie: 1-64 chars [a-zA-Z0-9_-]; all numeric limits must be >= 1",
		})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save guest session settings"})
}
