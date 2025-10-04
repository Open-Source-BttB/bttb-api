package middlewares

import (
	"bttb-ai/utils"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Authenticate authenticates the user with the access cookie or JWT token
// @param c *gin.Context
// @return The user ID
// @return An error if the authentication fails
func Authenticate(c *gin.Context) {
	userId, err := authenticateWithCookie(c)
	if err != nil {
		userId, err = authenticateWithJWT(c)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
			return
		}
	}

	c.Set("user_id", userId)
	c.Next()
}

// authenticateWithCookie authenticates the user with the access cookie
// @param c *gin.Context
// @return The user ID
// @return An error if the authentication fails
func authenticateWithCookie(c *gin.Context) (string, error) {
	accessCookie, err := c.Cookie(utils.AccessTokenCookie)
	if err != nil {
		return "", err
	}
	userId, err := utils.VerifyToken(accessCookie)
	if err != nil {
		return "", err
	}

	return userId, nil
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
