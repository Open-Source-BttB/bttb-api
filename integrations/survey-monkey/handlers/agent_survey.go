package handlers

import (
	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/models"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// metaRedacted returns meta JSON with sensitive legacy keys removed.
func metaRedacted(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	delete(m, "access_token")
	out, _ := json.Marshal(m)
	return out
}

// getAgentSurveyAssociation returns the agent-survey association: credential verification status,
// list of surveys (from DB), associated survey_id, and meta.
// GET /integrations/survey-monkey/agent-survey/:agent_id
func getAgentSurveyAssociation(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("agent_id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id required"})
		return
	}

	if _, err := models.GetAgentByID(agentID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	surveys, err := smmodels.ListSurveysFromDB()
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to list surveys"})
		return
	}

	cfg, err := smmodels.GetByAgentID(agentID)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusOK, gin.H{
				"agent_id":            agentID,
				"survey_id":           nil,
				"credential_id":       nil,
				"credential_verified": false,
				"meta":                nil,
				"surveys":             surveys,
				"created_at":          nil,
				"updated_at":          nil,
			})
			return
		}
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	// Ensure credential/token fields are not leaked in meta payload.
	if len(cfg.Meta) > 0 {
		cfg.Meta = metaRedacted(cfg.Meta)
	}
	var credentialVerified bool
	var credential *smmodels.Credential
	if cfg.CredentialID != nil && *cfg.CredentialID > 0 {
		var errCred error
		credential, errCred = smmodels.GetCredentialByIDSafe(*cfg.CredentialID, false)
		if errCred == nil {
			credentialVerified = credential.LastVerifiedAt != nil && credential.LastVerifyErr == ""
		}
	}
	resp := gin.H{
		"agent_id":            cfg.AgentID,
		"survey_id":           cfg.SurveyID,
		"credential_id":       cfg.CredentialID,
		"credential_verified": credentialVerified,
		"meta":                cfg.Meta,
		"surveys":             surveys,
		"created_at":          cfg.CreatedAt,
		"updated_at":          cfg.UpdatedAt,
	}
	if credential != nil {
		resp["credential"] = credential
	}
	c.JSON(http.StatusOK, resp)
}

// agentSurveyAssociationBody is the request body for POST agent-survey.
// Final save flow: credential_id + survey_id + meta(button_label,note).
type agentSurveyAssociationBody struct {
	SurveyID     string           `json:"survey_id"`
	CredentialID *int64           `json:"credential_id"`
	Meta         *agentSurveyMeta `json:"meta"`
}

type agentSurveyMeta struct {
	ButtonLabel string `json:"button_label"`
	Note        string `json:"note"`
}

// postAgentSurveyAssociation creates or updates an agent-survey association (upsert). POST /integrations/survey-monkey/agent-survey/:agent_id
// Credential verification/refresh is handled by POST /integrations/survey-monkey/credentials/verify.
func postAgentSurveyAssociation(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("agent_id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id required"})
		return
	}

	if _, err := models.GetAgentByID(agentID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}
	var req agentSurveyAssociationBody
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	surveyID := strings.TrimSpace(req.SurveyID)

	// Empty survey_id removes the association.
	if surveyID == "" {
		if err := smmodels.DeleteByAgentID(agentID); err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to remove agent-survey association"})
			return
		}
		c.Status(http.StatusNoContent)
		return
	}
	if req.CredentialID == nil || *req.CredentialID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "credential_id required"})
		return
	}
	if _, err := smmodels.GetCredentialByID(*req.CredentialID); err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusBadRequest, gin.H{"error": "credential not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load credential"})
		return
	}
	var meta json.RawMessage
	if req.Meta != nil && (strings.TrimSpace(req.Meta.ButtonLabel) != "" || strings.TrimSpace(req.Meta.Note) != "") {
		metaMap := make(map[string]string)
		if strings.TrimSpace(req.Meta.ButtonLabel) != "" {
			metaMap["button_label"] = strings.TrimSpace(req.Meta.ButtonLabel)
		}
		if strings.TrimSpace(req.Meta.Note) != "" {
			metaMap["note"] = strings.TrimSpace(req.Meta.Note)
		}
		if len(metaMap) > 0 {
			meta, _ = json.Marshal(metaMap)
		}
	}
	if err := smmodels.UpsertAgentSurvey(agentID, surveyID, req.CredentialID, meta); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to save agent-survey association"})
		return
	}
	cfg, _ := smmodels.GetByAgentID(agentID)
	if cfg == nil {
		c.JSON(http.StatusOK, gin.H{"agent_id": agentID, "survey_id": surveyID, "credential_id": req.CredentialID, "meta": req.Meta})
		return
	}
	cfg.Meta = metaRedacted(cfg.Meta)
	resp := gin.H{
		"agent_id":      cfg.AgentID,
		"survey_id":     cfg.SurveyID,
		"credential_id": cfg.CredentialID,
		"meta":          cfg.Meta,
		"created_at":    cfg.CreatedAt,
		"updated_at":    cfg.UpdatedAt,
	}
	credential, err := smmodels.GetCredentialByIDSafe(*req.CredentialID, false)
	if err == nil {
		resp["credential"] = credential
	}
	c.JSON(http.StatusOK, resp)
}

// deleteAgentSurveyAssociation removes the agent-survey association. DELETE /integrations/survey-monkey/agent-survey/:agent_id
func deleteAgentSurveyAssociation(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("agent_id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id required"})
		return
	}
	if _, err := models.GetAgentByID(agentID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}
	if err := smmodels.DeleteByAgentID(agentID); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to remove agent-survey association"})
		return
	}
	c.Status(http.StatusNoContent)
}
