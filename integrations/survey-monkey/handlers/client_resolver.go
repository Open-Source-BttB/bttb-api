package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"bttb/integrations/survey-monkey/client"
	smmodels "bttb/integrations/survey-monkey/models"

	"github.com/gin-gonic/gin"
)

func resolveOrganization(c *gin.Context) string {
	organization := strings.TrimSpace(c.Query("organization"))
	if organization == "" {
		organization = "default"
	}
	return strings.ToLower(organization)
}

// resolveSurveyMonkeyClient returns the API client for the resolved organization. Survey IDs are provided per-request (e.g. from path/query or sm_surveys_to_agent).
func resolveSurveyMonkeyClient(c *gin.Context) (*client.Client, bool) {
	organization := resolveOrganization(c)
	cfg, err := smmodels.GetOrganizationConfig(organization)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusBadRequest, gin.H{"error": "organization config not found"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return nil, false
	}
	if !cfg.IsActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "organization config is inactive"})
		return nil, false
	}

	apiClient, err := client.NewClient(cfg.AccessToken, cfg.APIBaseURL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return nil, false
	}
	return apiClient, true
}
