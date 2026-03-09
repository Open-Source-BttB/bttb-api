package handlers

import (
	"bttb/jobs"
	"net/http"

	"github.com/gin-gonic/gin"
)

// runSync runs the same logic as the cron ScheduleSurveyMonkeySync:
// per-agent credential-linked surveys from sm_surveys_to_agent + sm_credentials, synced with advisory lock.
func runSync(c *gin.Context) {
	synced, err := jobs.RunSurveyMonkeySyncOnce(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "SurveyMonkey sync completed (same as cron job)",
		"synced":  synced,
	})
}
