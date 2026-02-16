package handlers

import (
	smmodels "bttb/integrations/survey-monkey/models"
	"database/sql"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func getResponseContext(c *gin.Context) {
	email := strings.TrimSpace(c.Query("email"))
	if email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email is required"})
		return
	}

	ctxData, err := smmodels.GetSurveyResponseContextByEmail(email)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "response not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	format := strings.TrimSpace(strings.ToLower(c.Query("format")))
	if format == "text" {
		c.String(http.StatusOK, ctxData.ContextText)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"email":         ctxData.Email,
		"survey_id":     ctxData.SurveyID,
		"response_id":   ctxData.ResponseID,
		"collector_id":  ctxData.CollectorID,
		"resolved":      ctxData.Resolved,
		"context_text":  ctxData.ContextText,
		"response_json": ctxData.ResponseJSON,
	})
}
