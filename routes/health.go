package routes

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// checkHealth checks the health of the server
// @param c *gin.Context
// @return The health status
// @return An error if the health check fails
func checkHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "up and running"})
}
