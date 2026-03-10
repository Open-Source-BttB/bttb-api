package utils

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

// Cookie names and durations
var (
	AccessTokenCookie  = "access_token"
	RefreshTokenCookie = "refresh_token"
)

const (
	AccessTokenMaxAge  = 3600 * 2      // 2 hours
	RefreshTokenMaxAge = 3600 * 24 * 7 // 7 days
	DefaultMaxAge      = 86400         // 24 hours
)

func InitCookieNames() {
	profile := CurrentSiteProfile()
	AccessTokenCookie = profile.AccessTokenCookie
	RefreshTokenCookie = profile.RefreshTokenCookie
}

// SetCookie sets a cookie
// @param c *gin.Context
// @param name string
// @param value string
// @param maxAge int
func SetCookie(c *gin.Context, name string, value string, maxAge int) {
	if maxAge == 0 {
		maxAge = DefaultMaxAge
	}

	// Determine if we're in production for secure cookie setting
	isProduction := os.Getenv("APP_ENV") == "production"

	// Set domain based on environment
	var domain string
	if isProduction {
		// Always use app domain (with leading dot) in production
		domain = "." + os.Getenv("APP_DOMAIN")
	} else {
		// For development, get the domain from the request
		if host := c.Request.Header.Get("Host"); host != "" {
			// Strip port if present
			domain = strings.Split(host, ":")[0]
			// If it's not localhost, add leading dot
			if !strings.HasPrefix(domain, "localhost") {
				domain = "." + domain
			}
		}
	}

	log.Printf("Setting cookie %s on domain: <%s> value: %s", name, domain, value)

	cookie := &http.Cookie{
		Name:     name,
		Value:    url.QueryEscape(value), // Ensure the value is URL-safe
		Path:     "/",
		Domain:   domain,
		HttpOnly: true,                 // Prevents JavaScript access
		Secure:   isProduction,         // Only send over HTTPS in production
		SameSite: http.SameSiteLaxMode, // Required for cross-origin requests
		MaxAge:   maxAge,
	}

	// Set the cookie
	c.SetCookieData(cookie)

	// Also set the cookie in a header for debugging
	c.Header("X-Debug-Cookie", fmt.Sprintf("%s=%s; Domain=%s; Path=/; HttpOnly; Secure; SameSite=None",
		name,
		url.QueryEscape(value),
		domain))
}
