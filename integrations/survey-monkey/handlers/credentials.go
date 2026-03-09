package handlers

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"bttb/integrations/survey-monkey/client"
	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/models"

	"github.com/gin-gonic/gin"
)

type verifyCredentialBody struct {
	CredentialID *int64 `json:"credential_id"`
	Name         string `json:"name"`
	AccessToken  string `json:"access_token"`
	APIBaseURL   string `json:"api_base_url"`
	AgentID      string `json:"agent_id"` // required; on success upserts sm_surveys_to_agent for this agent (survey_id null until a survey is chosen)
}

func shouldRevealToken(c *gin.Context) bool {
	revealRaw := strings.TrimSpace(strings.ToLower(c.Query("reveal_token")))
	return revealRaw == "1" || revealRaw == "true" || revealRaw == "yes"
}

// listCredentials returns all active credentials (masked access_token by default).
func listCredentials(c *gin.Context) {
	reveal := shouldRevealToken(c)
	creds, err := smmodels.ListActiveCredentialsSafe(reveal)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list credentials"})
		return
	}
	c.JSON(http.StatusOK, creds)
}

// getCredential returns one credential by ID (masked access_token by default).
func getCredential(c *gin.Context) {
	idRaw := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseInt(idRaw, 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid credential id"})
		return
	}
	cred, err := smmodels.GetCredentialByIDSafe(id, shouldRevealToken(c))
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "credential not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read credential"})
		return
	}
	c.JSON(http.StatusOK, cred)
}

// verifyCredential validates token against SurveyMonkey API, stores/upserts credential row, and refreshes surveys.
func verifyCredential(c *gin.Context) {
	var req verifyCredentialBody
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	accessToken := strings.TrimSpace(req.AccessToken)
	apiBaseURL := strings.TrimSpace(req.APIBaseURL)
	name := strings.TrimSpace(req.Name)
	if accessToken == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "access_token required"})
		return
	}
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id required"})
		return
	}
	if _, err := models.GetAgentByID(agentID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent not found"})
		return
	}
	apiClient, err := client.NewClient(accessToken, apiBaseURL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	surveys, ok := fetchAndPersistSurveys(c, apiClient)
	if !ok {
		return
	}
	cred, err := smmodels.UpsertCredential(req.CredentialID, name, accessToken, apiBaseURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save credential"})
		return
	}
	if err := smmodels.UpsertAgentSurvey(agentID, "", &cred.ID, nil); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save or update agent-survey link"})
		return
	}
	// Return safe payload by default: masked token.
	safeCred, err := smmodels.GetCredentialByIDSafe(cred.ID, false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load credential"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"credential": safeCred,
		"surveys":    surveys,
	})
}
