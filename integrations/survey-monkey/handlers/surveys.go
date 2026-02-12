package handlers

import (
	"net/http"

	"bttb/integrations/survey-monkey/client"

	"github.com/gin-gonic/gin"
)

func listSurveys(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	items, err := apiClient.ListSurveys(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}
