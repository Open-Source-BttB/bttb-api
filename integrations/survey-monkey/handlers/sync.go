package handlers

import (
	"bttb/jobs"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func runSync(c *gin.Context) {
	organization := strings.TrimSpace(c.Query("organization"))
	if organization == "" {
		organization = "default"
	}

	since := time.Now().Add(-24 * time.Hour)
	if raw := strings.TrimSpace(c.Query("start_modified_at")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "start_modified_at must be RFC3339"})
			return
		}
		since = parsed
	}

	var until *time.Time
	if raw := strings.TrimSpace(c.Query("end_modified_at")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "end_modified_at must be RFC3339"})
			return
		}
		until = &parsed
	}

	result, err := jobs.RunSurveyMonkeySyncOnDemand(c.Request.Context(), organization, since, until)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	var untilValue interface{}
	if until != nil {
		untilValue = until.UTC().Format(time.RFC3339)
	}
	c.JSON(http.StatusOK, gin.H{
		"organization":        organization,
		"survey_id":           result.SurveyID,
		"since":               since.UTC().Format(time.RFC3339),
		"until":               untilValue,
		"new_user_candidates": result.NewUserEmailCandidates,
	})
}
