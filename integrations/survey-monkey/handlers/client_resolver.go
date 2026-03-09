package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"bttb/integrations/survey-monkey/client"
	smmodels "bttb/integrations/survey-monkey/models"

	"github.com/gin-gonic/gin"
)

// resolveSurveyMonkeyClientByCredentialID returns the API client using one sm_credentials row.
func resolveSurveyMonkeyClientByCredentialID(c *gin.Context, credentialID int64) (*client.Client, bool) {
	cred, err := smmodels.GetCredentialByID(credentialID)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "credential not found"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return nil, false
	}
	if !cred.IsActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "credential is inactive"})
		return nil, false
	}
	if cred.LastVerifiedAt == nil || strings.TrimSpace(cred.LastVerifyErr) != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "credential is not verified successfully"})
		return nil, false
	}
	apiClient, err := client.NewClient(cred.AccessToken, cred.APIBaseURL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return nil, false
	}
	return apiClient, true
}

// resolveSurveyMonkeyClientByAgentID returns the API client from agent binding's credential_id.
// Use when the request is scoped to an agent (e.g. GET /surveys?agent_id=...&refresh=true).
func resolveSurveyMonkeyClientByAgentID(c *gin.Context, agentID string) (*client.Client, bool) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id required"})
		return nil, false
	}
	link, err := smmodels.GetByAgentID(agentID)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "agent has no SurveyMonkey link"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return nil, false
	}
	if link.CredentialID == nil || *link.CredentialID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent link has no credential_id"})
		return nil, false
	}
	return resolveSurveyMonkeyClientByCredentialID(c, *link.CredentialID)
}

// resolveSurveyMonkeyClient resolves the API client from query param `agent_id`.
// This is the only supported runtime resolution path.
func resolveSurveyMonkeyClient(c *gin.Context) (*client.Client, bool) {
	agentID := strings.TrimSpace(c.Query("agent_id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id query param required"})
		return nil, false
	}
	return resolveSurveyMonkeyClientByAgentID(c, agentID)
}
