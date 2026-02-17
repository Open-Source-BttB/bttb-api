package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func listSurveys(c *gin.Context) {
	apiClient, _, ok := resolveSurveyMonkeyClient(c)
	if !ok {
		return
	}

	var err error
	items, err := apiClient.ListSurveys(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}
