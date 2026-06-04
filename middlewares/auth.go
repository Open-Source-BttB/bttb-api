package middlewares

import (
	"bttb/models"
	"bttb/utils"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// TryAuthenticateOptional loads user_id when a valid access token is present (cookie or Bearer JWT).
// Does not abort the request when unauthenticated. Used by public guest routes so logged-in users
// are not subject to anonymous trial session limits.
func TryAuthenticateOptional(c *gin.Context) bool {
	if userID, ok := optionalAccessTokenUserID(c); ok {
		c.Set("user_id", userID)
		return true
	}
	return false
}

func optionalAccessTokenUserID(c *gin.Context) (string, bool) {
	if accessCookie, err := c.Cookie(utils.AccessTokenCookie); err == nil {
		if userID, err := utils.VerifyToken(strings.TrimSpace(accessCookie)); err == nil && userID != "" {
			return userID, true
		}
	}

	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		token := strings.TrimSpace(auth[7:])
		if userID, err := utils.VerifyToken(token); err == nil && userID != "" {
			return userID, true
		}
	}
	return "", false
}

// Authenticate authenticates the user with the access cookie or JWT token
// @param c *gin.Context
// @return The user ID
// @return An error if the authentication fails
func Authenticate(c *gin.Context) {
	var userId string
	var cookieErr error
	var httpStatus int

	userId, httpStatus, cookieErr = authenticateWithCookie(c)
	if cookieErr != nil {
		// userId, jwtErr = authenticateWithJWT(c)
		// if jwtErr != nil {
		fmt.Println("cookieErr", cookieErr)
		c.AbortWithStatusJSON(httpStatus, gin.H{"error": "Unauthorized"})
		return
		// }
	}

	c.Set("user_id", userId)
	c.Next()
}

// AuthenticateWithRole authenticates the user and attaches their role to context.
// It behaves like Authenticate but also loads user_role when available.
func AuthenticateWithRole(c *gin.Context) {
	var userId string
	var cookieErr error
	var httpStatus int

	userId, httpStatus, cookieErr = authenticateWithCookie(c)
	if cookieErr != nil {
		fmt.Println("cookieErr", cookieErr)
		c.AbortWithStatusJSON(httpStatus, gin.H{"error": "Unauthorized"})
		return
	}

	c.Set("user_id", userId)

	// Best-effort role lookup; failure should not block authenticated access.
	if userRole, err := models.GetUserRole(userId); err == nil {
		c.Set("user_role", userRole.Role)
	} else if err != nil && err != models.ErrNoRole {
		log.Printf("AuthenticateWithRole: failed to load user role for %s: %v", userId, err)
	}

	c.Next()
}

// authenticateWithCookie authenticates the user with the access cookie
// @param c *gin.Context
// @return The user ID
// @return The HTTP status code
// @return An error if the authentication fails
func authenticateWithCookie(c *gin.Context) (string, int, error) {
	accessCookie, err := c.Cookie(utils.AccessTokenCookie)
	_, refreshErr := c.Cookie(utils.RefreshTokenCookie)
	if err != nil {
		if refreshErr != nil {
			// since there is no refresh cookie, we return 403, so we dont try a refresh from URL
			return "", http.StatusForbidden, err
		}
		return "", http.StatusUnauthorized, err
	}

	userId, err := utils.VerifyToken(accessCookie)
	if err != nil {
		if refreshErr != nil {
			// since there is no refresh cookie, we return 403, so we dont try a refresh from URL
			return "", http.StatusForbidden, err
		}
		return "", http.StatusUnauthorized, err
	}

	fmt.Println(":::::::::::::::::::: authenticateWithCookie userId", userId)
	return userId, http.StatusOK, nil
}

// authenticateWithJWT authenticates the user with the JWT token
// @param c *gin.Context
// @return The user ID
// @return An error if the authentication fails
func authenticateWithJWT(c *gin.Context) (string, error) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		return "", errors.New("no authorization header")
	}

	// Extract token from "Bearer <token>"
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		return "", errors.New("invalid authorization header")
	}

	userId, err := utils.VerifyToken(parts[1])
	if err != nil {
		return "", errors.New("invalid token")
	}

	return userId, nil
}
