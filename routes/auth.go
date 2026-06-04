package routes

import (
	"bttb/jobs"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// requestMagicLink requests a magic link for the user
// @param c *gin.Context
// @return The magic link
// @return An error if the magic link request fails
func requestMagicLink(c *gin.Context) {
	var emailHash models.EmailHash
	var req struct {
		Email      string `json:"email" binding:"required,email"`
		ReturnHash bool   `json:"return_hash"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid email request", "error": err.Error()})
		return
	}
	emailHash.Email = req.Email

	appUrlApi := os.Getenv("APP_URL_API")
	if appUrlApi == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "App URL API not set"})
		return
	}

	hash, err := utils.GenerateHash(32)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate hash"})
		return
	}

	emailHash.Hash = hash
	emailHash.ExpiresAt = time.Now().Add(time.Duration(templates.EXPIRATION_TIME_HOURS) * time.Hour)
	if err := emailHash.Save(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	magicLink := utils.GenerateMagicLink(emailHash.Hash, appUrlApi)

	// Generate email content using templates
	emailData := templates.LoginEmailData{
		Name:     "",
		LoginURL: magicLink,
	}

	htmlContent, textContent, err := templates.GetLoginEmailTemplate(emailData)
	if err != nil {
		log.Printf("Failed to generate email template: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate email content"})
		return
	}

	appName := utils.GetEnv("APP_NAME", "App")
	subject := fmt.Sprintf("🎯🤖 Sign in to %s", appName)

	// Send email in background (non-blocking) with both HTML and text content
	jobs.SendEmailJobWithTemplate(emailHash.Email, subject, textContent, htmlContent)

	// Testing helper: optionally return the hash so API tests can complete the flow without email
	if req.ReturnHash {
		c.JSON(http.StatusOK, gin.H{"message": "Magic link generated", "hash": emailHash.Hash})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Magic link sent to your email"})
}

// magicLinkHandler handles the magic link
// @param c *gin.Context
// @return The magic link
// @return An error if the magic link request fails
func magicLinkHandler(c *gin.Context) {
	hash := c.Query("hash")
	if hash == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Hash is required"})
		return
	}

	webURL := utils.GetEnv("APP_URL_WEB", "/")

	// Email hash handling (includes optional acquisition attribution context)
	emailHash, err := models.GetNonExpiredEmailHash(hash)
	if err != nil {
		redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, err.Error())
		c.Redirect(http.StatusTemporaryRedirect, redirectURL)
		return
	}
	email := emailHash.Email

	// User handling
	user, err := models.GetUserByEmail(email)
	if err == sql.ErrNoRows {
		now := time.Now()
		user = &models.User{
			Email:               email,
			FirstName:           "",
			LastName:            "",
			AcquisitionSource:   emailHash.AcquisitionSource,
			AcquisitionMetadata: emailHash.AcquisitionMetadata,
			ConfirmedAt:         &now,
		}
		if err := user.Save(); err != nil {
			redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, "server-error-02")
			c.Redirect(http.StatusTemporaryRedirect, redirectURL)
			return
		}
	} else if err != nil {
		fmt.Printf("Failed to get user by email: %v", err)
		redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, "server-error-03")
		c.Redirect(http.StatusTemporaryRedirect, redirectURL)
		return
	}

	// Existing users: mark confirmed only once (when currently NULL).
	if user.ConfirmedAt == nil {
		if err := models.MarkUserConfirmed(user.ID); err != nil {
			redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, "server-error-08")
			c.Redirect(http.StatusTemporaryRedirect, redirectURL)
			return
		}
		now := time.Now()
		user.ConfirmedAt = &now
	}

	// Sesion JWT token handling
	accessToken, err := utils.GenerateToken(user.ID)
	if err != nil {
		redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, "server-error-04")
		c.Redirect(http.StatusTemporaryRedirect, redirectURL)
		return
	}

	// Refresh token handling
	refreshToken, err := utils.GenerateHash(36)
	if err != nil {
		redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, "server-error-05")
		c.Redirect(http.StatusTemporaryRedirect, redirectURL)
		return
	}
	refreshTokenModel := models.RefreshToken{
		UserID:    user.ID,
		Token:     refreshToken,
		ExpiresAt: time.Now().Add(utils.RefreshTokenMaxAge * time.Hour),
	}
	if err := refreshTokenModel.Save(); err != nil {
		redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, "server-error-06")
		c.Redirect(http.StatusTemporaryRedirect, redirectURL)
		return
	}

	now := time.Now()
	user.LastLogin = &now
	if err := user.Update(); err != nil {
		redirectURL := fmt.Sprintf("%s/login?reason=%s", webURL, "server-error-07")
		c.Redirect(http.StatusTemporaryRedirect, redirectURL)
		return
	}

	utils.SetCookie(c, utils.AccessTokenCookie, accessToken, utils.AccessTokenMaxAge)
	utils.SetCookie(c, utils.RefreshTokenCookie, refreshToken, utils.RefreshTokenMaxAge)

	claimGuestTrialOnLogin(c, user.ID)

	redirectPath := resolveMagicLinkRedirectPath(c.Query("redirect"))
	redirectURL := buildWebRedirectURL(webURL, redirectPath)
	c.Redirect(http.StatusTemporaryRedirect, redirectURL)
}

func resolveMagicLinkRedirectPath(rawRedirect string) string {
	defaultPath := "/verify"
	redirectPath := strings.TrimSpace(rawRedirect)
	if redirectPath == "" {
		return defaultPath
	}
	if !strings.HasPrefix(redirectPath, "/") || strings.HasPrefix(redirectPath, "//") {
		return defaultPath
	}
	parsed, err := url.Parse(redirectPath)
	if err != nil || parsed.IsAbs() || parsed.Host != "" {
		return defaultPath
	}
	if strings.ContainsAny(redirectPath, "\r\n") {
		return defaultPath
	}
	return redirectPath
}

func buildWebRedirectURL(webURL string, redirectPath string) string {
	return fmt.Sprintf("%s%s", strings.TrimRight(webURL, "/"), redirectPath)
}

// refreshTokenHandler refreshes the token
// @param c *gin.Context
// @return The refreshed token
// @return An error if the token refresh fails
func refreshTokenHandler(c *gin.Context) {

	allCookies := c.Request.Cookies()

	// Collect all refresh token cookies
	var refreshTokens []string
	for _, cookie := range allCookies {
		if cookie.Name == utils.RefreshTokenCookie {
			refreshTokens = append(refreshTokens, cookie.Value)
		}
	}

	var validRefreshToken *models.RefreshToken
	for _, refreshToken := range refreshTokens {
		validRefreshToken = models.GetValidRefreshToken(refreshToken)
		if validRefreshToken != nil {
			break
		}
	}

	if validRefreshToken == nil {
		utils.SetCookie(c, utils.RefreshTokenCookie, "", -1)
		utils.SetCookie(c, utils.AccessTokenCookie, "", -1)
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden"})
		return
	}

	// Revoke the existing refresh token
	if err := validRefreshToken.Revoke(); err != nil {
		// just log the error
		log.Printf("Failed to revoke refresh token: %v", err)
	}

	newAccessToken, err := utils.GenerateToken(validRefreshToken.UserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate access token"})
		return
	}

	newRefreshToken, err := utils.GenerateHash(36)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate refresh token"})
		return
	}
	newRefreshTokenModel := models.RefreshToken{
		UserID:    validRefreshToken.UserID,
		Token:     newRefreshToken,
		ExpiresAt: time.Now().Add(utils.RefreshTokenMaxAge * time.Hour),
	}
	if err := newRefreshTokenModel.Save(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save refresh token"})
		return
	}

	if err := models.UpdateLastLogin(validRefreshToken.UserID); err != nil {
		// just log the error
		log.Printf("Error updating last login: %v", err)
	}

	utils.SetCookie(c, utils.AccessTokenCookie, newAccessToken, utils.AccessTokenMaxAge)
	utils.SetCookie(c, utils.RefreshTokenCookie, newRefreshToken, utils.RefreshTokenMaxAge)

	claimGuestTrialOnLogin(c, validRefreshToken.UserID)

	c.JSON(http.StatusOK, gin.H{
		"access_token":  newAccessToken,
		"refresh_token": newRefreshToken,
	})
}

// logoutHandler logs out the user
// @param c *gin.Context
// @return The logged out user
// @return An error if the logout fails
func logoutHandler(c *gin.Context) {
	utils.SetCookie(c, utils.AccessTokenCookie, "", -1)
	utils.SetCookie(c, utils.RefreshTokenCookie, "", -1)
	c.JSON(http.StatusOK, gin.H{"message": "Logged out"})
}
