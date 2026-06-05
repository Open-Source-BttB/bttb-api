package routes

import (
	"bttb/db"
	"bttb/models"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func listAIProviders(c *gin.Context) {
	items, err := models.ListAIProviders()
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func listAIModels(c *gin.Context) {
	var providerID *int
	var providerName *string
	if v := c.Query("ai_provider_id"); v != "" {
		if id, err := strconv.Atoi(v); err == nil {
			providerID = &id
		}
	}
	if v := c.Query("provider_name"); v != "" {
		providerName = &v
	}
	items, err := models.ListAIModels(providerID, providerName)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func getAIModelByID(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	m, err := models.GetAIModelByID(id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	} else if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, m)
}

func getAIModelByModelID(c *gin.Context) {
	modelID := c.Param("model_id")
	m, err := models.GetAIModelByModelID(modelID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	} else if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, m)
}

// PATCH /ai/models/:id intentionally not exposed (models are not edited via web)

type createAIModelConfigRequest struct {
	AIModelID  int             `json:"ai_model_id"`
	AgentID    string          `json:"agent_id"`
	Name       *string         `json:"name"`
	Parameters json.RawMessage `json:"parameters"`
	IsActive   *bool           `json:"is_active"`
}

func createAIModelConfig(c *gin.Context) {
	var req createAIModelConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if strings.TrimSpace(req.AgentID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id required"})
		return
	}
	out, err := models.CreateOrUpdateAIModelConfig(models.CreateAIModelConfigInput{
		AIModelID:  req.AIModelID,
		AgentID:    req.AgentID,
		Name:       req.Name,
		Parameters: req.Parameters,
		IsActive:   req.IsActive,
	})
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func getPlatformDefaultModelConfig(c *gin.Context) {
	out, err := models.GetPlatformDefaultConfig()
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "default config not found"})
		return
	} else if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

type updateAIModelConfigRequest struct {
	AIModelID  int              `json:"ai_model_id"`
	Name       *string          `json:"name"`
	Parameters *json.RawMessage `json:"parameters"`
	IsActive   *bool            `json:"is_active"`
}

func updateAIModelConfig(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req updateAIModelConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	out, err := models.UpdateAIModelConfig(id, models.AIModelConfigUpdate{
		AIModelID:  req.AIModelID,
		Name:       req.Name,
		Parameters: req.Parameters,
		IsActive:   req.IsActive,
	})
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "model config not found"})
		return
	} else if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// getPublicAgentModelConfig is the guest-trial alias for agent model config (demo agent only).
func getPublicAgentModelConfig(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("agent_id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid agent_id"})
		return
	}
	if !models.IsDemoAgent(agentID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Agent not available for trial"})
		return
	}
	getActiveAIModelConfigForAgent(c)
}

// getActiveAIModelConfigForAgent returns the active ai_model_config (with model details) for an agent
func getActiveAIModelConfigForAgent(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("agent_id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid agent_id"})
		return
	}
	cfg, err := models.ResolveModelParamsForAgent(agentID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "active config not found"})
		return
	} else if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, cfg)
}

// deleteAgentActiveAIModelConfigs deletes active ai_model_config rows for an agent
func deleteAgentActiveAIModelConfigs(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("agent_id"))
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid agent_id"})
		return
	}
	res, err := db.DB.Exec(`DELETE FROM ai_model_configs WHERE agent_id = $1 AND is_active = TRUE`, agentID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	affected, _ := res.RowsAffected()
	c.JSON(http.StatusOK, gin.H{"deleted": affected})
}
