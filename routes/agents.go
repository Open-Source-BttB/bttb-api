package routes

import (
	"bttb/middlewares"
	"bttb/models"
	"database/sql"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// agentListEntry is used when mine=true to include last interaction time for agents the user chatted with but doesn't own.
type agentListEntry struct {
	models.Agent
	InteractedAt *time.Time `json:"interacted_at,omitempty"`
}

// listAgents returns agents available to the authenticated user.
// When mine=true, also appends agents the user has interacted with (from chat_conversations), marked with interacted_at.
func listAgents(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return
	}

	includeStock := c.Query("is_stock") == "true"
	includeMarketplace := c.Query("is_marketplace") == "true"
	includeMine := c.Query("mine") == "true"
	includeUnassigned := false

	// Super-admin (and higher) can see unassigned agents when requesting "mine"
	if includeMine {
		if role, err := middlewares.GetUserRoleFromContext(c); err == nil && models.HasAccess(role, models.RoleSuperAdmin) {
			includeUnassigned = true
		}
	}

	var (
		agents []models.Agent
		err    error
	)
	if includeStock || includeMarketplace || includeMine {
		agents, err = models.ListAgentsFiltered(userID, includeStock, includeMarketplace, includeMine, includeUnassigned, 50)
	} else {
		agents, err = models.ListAgentsForUser(userID, 50)
	}
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	// When mine=true, add agents the user interacted with (from chat_conversations) that are not already in the list.
	if includeMine {
		seen := make(map[string]bool)
		for _, a := range agents {
			seen[a.ID] = true
		}
		excludeIDs := make([]string, 0, len(seen))
		for id := range seen {
			excludeIDs = append(excludeIDs, id)
		}
		interactedAgents, err := models.GetAgentInteractionsForUser(userID, excludeIDs)
		if err != nil {
			log.Printf("listAgents GetAgentInteractionsForUser: %v", err)
			interactedAgents = nil
		}
		entries := make([]agentListEntry, 0, len(agents)+len(interactedAgents))
		for _, a := range agents {
			entries = append(entries, agentListEntry{Agent: a})
		}
		for _, ia := range interactedAgents {
			entries = append(entries, agentListEntry{Agent: ia.Agent, InteractedAt: ia.InteractedAt})
		}
		c.JSON(http.StatusOK, entries)
		return
	}

	c.JSON(http.StatusOK, agents)
}

// getAgent returns a specific agent by id
func getAgent(c *gin.Context) {
	id := c.Param("id")
	if c.Query("is_alias") == "true" {
		resolved, err := models.ResolveAlias("agent", id)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Agent alias not found"})
			return
		} else if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		id = resolved
	}
	a, err := models.GetAgentByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}
	// Optionally include agent-specific active ai_model_config and its ai_model (if any)
	type response struct {
		*models.Agent `json:",inline"`
		AIModelConfig *models.ResolvedAiModelConfig `json:"ai_model_config,omitempty"`
	}
	log.Println("agent: ", a.ID)
	resp := response{Agent: a}
	if with, err := models.ResolveModelParamsForAgent(a.ID); err == nil && with != nil {
		resp.AIModelConfig = with
	}
	c.JSON(http.StatusOK, &resp)
}

type upsertAgentRequest struct {
	Name          string  `json:"name"`
	Description   *string `json:"description"`
	Personality   *string `json:"personality"`
	Intro         *string `json:"intro"`
	IsStock       *bool   `json:"is_stock"`
	IsPublic      *bool   `json:"is_public"`
	IsMarketplace *bool   `json:"is_marketplace"`
}

// createAgent creates a new agent owned by the authenticated user
func createAgent(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return
	}

	var req upsertAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	agent := &models.Agent{
		Name: req.Name,
	}
	// optional fields (missing or empty intro is stored as NULL → system default)
	agent.CreatorID = &userID
	agent.Description = req.Description
	agent.Personality = req.Personality
	agent.Intro = req.Intro
	if req.IsStock != nil {
		agent.IsStock = *req.IsStock
	}
	if req.IsPublic != nil {
		agent.IsPublic = *req.IsPublic
	}
	if req.IsMarketplace != nil {
		agent.IsMarketplace = *req.IsMarketplace
	}

	if err := agent.Save(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
	}
	c.JSON(http.StatusCreated, agent)
}

// updateAgent updates mutable fields of an agent the user owns
func updateAgent(c *gin.Context) {
	id := c.Param("id")
	a, err := models.GetAgentByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	var req upsertAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if req.Name != "" {
		a.Name = req.Name
	}
	if req.Description != nil {
		a.Description = req.Description
	}
	if req.Personality != nil {
		a.Personality = req.Personality
	}
	// Missing, null, or empty intro → clear in DB (NULL = use system default)
	if req.Intro != nil && *req.Intro != "" && strings.TrimSpace(*req.Intro) != "" {
		a.Intro = req.Intro
	} else {
		a.Intro = nil
	}
	if req.IsStock != nil {
		a.IsStock = *req.IsStock
	}
	if req.IsPublic != nil {
		a.IsPublic = *req.IsPublic
	}
	if req.IsMarketplace != nil {
		a.IsMarketplace = *req.IsMarketplace
	}

	if err := a.Update(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

// deleteAgent deletes an agent
func deleteAgent(c *gin.Context) {
	id := c.Param("id")
	a := &models.Agent{ID: id}
	if err := a.Delete(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusNoContent)
}
