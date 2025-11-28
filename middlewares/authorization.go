package middlewares

import (
	"bttb/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

// RequireRole creates middleware that enforces a minimum role requirement
// The middleware loads the user's role and caches it in the gin context
func RequireRole(minRole models.UserRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		userIDValue, exists := c.Get("user_id")
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
			return
		}

		userID, ok := userIDValue.(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
			return
		}

		// Get user role from database
		userRole, err := models.GetUserRole(userID)
		if err != nil {
			if err == models.ErrNoRole {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
			return
		}

		// Check if user has required access level
		if !models.HasAccess(userRole.Role, minRole) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
			return
		}

		// Cache the role in context for later use
		c.Set("user_role", userRole.Role)
		c.Next()
	}
}

// GetUserRoleFromContext retrieves the user's role from gin context
// Returns models.ErrNoRole if no role is cached (shouldn't happen after RequireRole middleware)
func GetUserRoleFromContext(c *gin.Context) (models.UserRole, error) {
	roleValue, exists := c.Get("user_role")
	if !exists {
		return "", models.ErrNoRole
	}

	role, ok := roleValue.(models.UserRole)
	if !ok {
		return "", models.ErrNoRole
	}

	return role, nil
}
