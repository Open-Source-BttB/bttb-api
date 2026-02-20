package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/models"

	"github.com/gin-gonic/gin"
)

// getAgentSurveyAssociation returns the agent-survey association for the given agent_id.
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
	cfg, err := smmodels.GetByAgentID(agentID)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusOK, gin.H{"agent_id": agentID, "survey_id": nil, "org_config_id": nil, "meta": nil})
			return
		}
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, cfg)
}

// agentSurveyAssociationBody is the request body for POST agent-survey. Meta supports button_label and note.
type agentSurveyAssociationBody struct {
	SurveyID    string           `json:"survey_id"`
	OrgConfigID *int64           `json:"org_config_id"`
	Meta        *agentSurveyMeta `json:"meta"`
}

type agentSurveyMeta struct {
	ButtonLabel string `json:"button_label"`
	Note        string `json:"note"`
}

// postAgentSurveyAssociation creates or updates an agent-survey association (upsert). POST /integrations/survey-monkey/agent-survey/:agent_id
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
	if err := smmodels.UpsertAgentSurvey(agentID, strings.TrimSpace(req.SurveyID), req.OrgConfigID, meta); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to save agent-survey association"})
		return
	}
	cfg, _ := smmodels.GetByAgentID(agentID)
	if cfg == nil {
		var sid interface{} = nil
		if strings.TrimSpace(req.SurveyID) != "" {
			sid = req.SurveyID
		}
		c.JSON(http.StatusOK, gin.H{"agent_id": agentID, "survey_id": sid, "org_config_id": req.OrgConfigID, "meta": req.Meta})
		return
	}
	c.JSON(http.StatusOK, cfg)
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
