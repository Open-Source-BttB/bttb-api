package middlewares

import (
	"bttb/utils"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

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
