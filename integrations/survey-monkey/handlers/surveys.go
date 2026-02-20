package handlers

import (
	"net/http"
	"strings"
	"time"

	smmodels "bttb/integrations/survey-monkey/models"

	"github.com/gin-gonic/gin"
)

// listSurveys returns surveys from our DB. If refresh=true, fetches from SurveyMonkey API, saves to DB, then returns from DB.
func listSurveys(c *gin.Context) {
	refresh := strings.TrimSpace(strings.ToLower(c.Query("refresh"))) == "true"

	if refresh {
		apiClient, ok := resolveSurveyMonkeyClient(c)
		if !ok {
			return
		}
		items, err := apiClient.ListSurveys(c.Request.Context())

		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		for _, item := range items {
			surveyID := strings.TrimSpace(item.ID)
			surveyName := strings.TrimSpace(item.Title)
			if surveyName == "" {
				surveyName = surveyID
			}
			if surveyID == "" {
				continue
			}
			var modifiedAt *time.Time
			if s := strings.TrimSpace(item.DateModified); s != "" {
				// SurveyMonkey may return "2026-02-12T17:38:00" (no zone) or "2026-02-12T17:38:00Z"
				if t, err := time.Parse(time.RFC3339, s); err == nil {
					modifiedAt = &t
				} else if t, err := time.ParseInLocation("2006-01-02T15:04:05", s, time.UTC); err == nil {
					modifiedAt = &t
				}
			}

			if _, err := smmodels.UpsertSurvey(surveyID, surveyName, modifiedAt); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save survey to database", "survey_id": surveyID, "detail": err.Error()})
				return
			}
		}
	}

	list, err := smmodels.ListSurveysFromDB()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list surveys from database"})
		return
	}
	c.JSON(http.StatusOK, list)
}
