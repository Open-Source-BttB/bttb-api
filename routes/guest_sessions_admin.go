package routes

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"bttb/models"
)

func registerGuestSessionsAdminRoutes(admin *gin.RouterGroup) {
	admin.GET("/guest-sessions", listGuestSessions)
	admin.GET("/guest-sessions/archive", listArchivedGuestSessions)
	registerGuestSessionSettingsAdminRoutes(admin)
}

func listGuestSessions(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	sessions, err := models.ListGuestSessions(limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list guest sessions"})
		return
	}
	if sessions == nil {
		sessions = []models.GuestSession{}
	}
	c.JSON(http.StatusOK, sessions)
}

func listArchivedGuestSessions(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	archived, err := models.ListArchivedGuestSessionUsage(limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list archived guest sessions"})
		return
	}
	if archived == nil {
		archived = []models.GuestSessionUsageArchive{}
	}
	c.JSON(http.StatusOK, archived)
}
