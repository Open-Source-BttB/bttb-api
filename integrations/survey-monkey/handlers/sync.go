package handlers

import (
	"net/http"
	"strings"
	"time"

	surveymonkey "bttb/integrations/survey-monkey"
	"bttb/utils"

	"github.com/gin-gonic/gin"
)

func runSync(c *gin.Context) {
	surveyID := strings.TrimSpace(c.Query("survey_id"))
	if surveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id is required"})
		return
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

	appUrlApi := utils.GetEnv("APP_URL_API", "")
	result, err := surveymonkey.ProcessRecentResponses(c.Request.Context(), surveyID, since, appUrlApi)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"survey_id":           surveyID,
		"since":               since.UTC().Format(time.RFC3339),
		"new_user_candidates": result.NewUserEmailCandidates,
	})
}
