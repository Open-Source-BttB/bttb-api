package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"bttb/integrations/survey-monkey/client"
	smmodels "bttb/integrations/survey-monkey/models"

	"github.com/gin-gonic/gin"
)

func fetchAndPersistSurveys(c *gin.Context, apiClient *client.Client) ([]smmodels.SurveyMetaItem, bool) {
	items, err := apiClient.ListSurveys(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return nil, false
	}
	surveys := make([]smmodels.SurveyMetaItem, 0, len(items))
	for _, item := range items {
		surveyID := strings.TrimSpace(item.ID)
		surveyName := strings.TrimSpace(item.Title)
		if surveyName == "" {
			surveyName = surveyID
		}
		if surveyID == "" {
			continue
		}
		surveys = append(surveys, smmodels.SurveyMetaItem{ID: surveyID, Title: surveyName})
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
			return nil, false
		}
	}
	return surveys, true
}

// listSurveys returns surveys from our DB. If refresh=true, fetches from SurveyMonkey API, saves to DB, then returns from DB.
// Query: refresh=true with agent_id or credential_id to get a fresh list from the SM platform.
func listSurveys(c *gin.Context) {
	refresh := strings.TrimSpace(strings.ToLower(c.Query("refresh"))) == "true"
	agentID := strings.TrimSpace(c.Query("agent_id"))
	credentialIDRaw := strings.TrimSpace(c.Query("credential_id"))

	if refresh {
		var apiClient *client.Client
		var ok bool
		if credentialIDRaw != "" {
			credentialID, err := strconv.ParseInt(credentialIDRaw, 10, 64)
			if err != nil || credentialID <= 0 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid credential_id"})
				return
			}
			apiClient, ok = resolveSurveyMonkeyClientByCredentialID(c, credentialID)
		} else if agentID != "" {
			apiClient, ok = resolveSurveyMonkeyClientByAgentID(c, agentID)
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id or credential_id required when refresh=true"})
			return
		}
		if !ok {
			return
		}
		if _, ok := fetchAndPersistSurveys(c, apiClient); !ok {
			return
		}
	}

	list, err := smmodels.ListSurveysFromDB()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list surveys from database"})
		return
	}
	c.JSON(http.StatusOK, list)
}
