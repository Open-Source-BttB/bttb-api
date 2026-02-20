package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	smmodels "bttb/integrations/survey-monkey/models"

	"github.com/gin-gonic/gin"
)

// organizationConfigResponse is the safe API view of sm_organization_configs (no client_secret or access_token).
type organizationConfigResponse struct {
	ID           int64   `json:"id"`
	Organization string  `json:"organization"`
	AppName      *string `json:"app_name,omitempty"`
	ClientID     string  `json:"client_id"`
	APIBaseURL   string  `json:"api_base_url"`
	IsActive     bool    `json:"is_active"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

// getOrganizationConfig returns one organization config from sm_organization_configs by name.
// GET /integrations/survey-monkey/organization?organization=default
// Sensitive fields (client_secret, access_token) are omitted from the response.
func getOrganizationConfig(c *gin.Context) {
	organization := strings.TrimSpace(c.Query("organization"))
	if organization == "" {
		organization = "default"
	}
	organization = strings.ToLower(organization)

	cfg, err := smmodels.GetOrganizationConfig(organization)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "organization config not found", "organization": organization})
			return
		}
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to load organization config"})
		return
	}

	c.JSON(http.StatusOK, organizationConfigResponse{
		ID:           cfg.ID,
		Organization: cfg.Organization,
		AppName:      cfg.AppName,
		ClientID:     cfg.ClientID,
		APIBaseURL:   cfg.APIBaseURL,
		IsActive:     cfg.IsActive,
		CreatedAt:    cfg.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:    cfg.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}
