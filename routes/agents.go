package routes

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"bttb/middlewares"
	"bttb/models"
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

// putAgentRequest is used for PUT (full replace). Missing fields are set to nil/empty.
type putAgentRequest struct {
	Name          string  `json:"name"`
	Description   *string `json:"description"`
	Personality   *string `json:"personality"`
	IsStock       *bool   `json:"is_stock"`
	IsPublic      *bool   `json:"is_public"`
	IsMarketplace *bool   `json:"is_marketplace"`
}

// optionalString tracks whether a JSON key was present (PATCH: omit = leave existing).
type optionalString struct {
	Present bool
	Value   *string
}

func (o *optionalString) UnmarshalJSON(data []byte) error {
	o.Present = true
	if len(data) == 4 && string(data) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}

// optionalBool tracks whether a JSON key was present (PATCH: omit = leave existing).
type optionalBool struct {
	Present bool
	Value   bool
}

func (o *optionalBool) UnmarshalJSON(data []byte) error {
	o.Present = true
	if len(data) == 4 && string(data) == "null" {
		o.Value = false
		return nil
	}
	return json.Unmarshal(data, &o.Value)
}

// optionalJSON tracks whether a JSON key was present (PATCH: omit = leave existing).
type optionalJSON struct {
	Present bool
	Value   *json.RawMessage
}

func (o *optionalJSON) UnmarshalJSON(data []byte) error {
	o.Present = true
	if len(data) == 4 && string(data) == "null" {
		o.Value = nil
		return nil
	}
	raw := json.RawMessage(data)
	o.Value = &raw
	return nil
}

// patchAgentRequest is used for PATCH (partial update). Only present fields are applied.
type patchAgentRequest struct {
	Name          optionalString `json:"name"`
	Description   optionalString `json:"description"`
	Personality   optionalString `json:"personality"`
	Intro         optionalString `json:"intro"`
	IntroOptions  optionalJSON   `json:"intro_options"`
	IsStock       optionalBool   `json:"is_stock"`
	IsPublic      optionalBool   `json:"is_public"`
	IsMarketplace optionalBool   `json:"is_marketplace"`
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

	var req putAgentRequest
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
	agent.CreatorID = &userID
	agent.Description = req.Description
	agent.Personality = req.Personality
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

// putAgent fully replaces an agent (PUT). Any field missing in the body is set to nil/empty.
func putAgent(c *gin.Context) {
	id := c.Param("id")
	a, err := models.GetAgentByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	var req putAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	a.Name = req.Name
	a.Description = req.Description
	if req.IsStock != nil {
		a.IsStock = *req.IsStock
	} else {
		a.IsStock = false
	}
	if req.IsPublic != nil {
		a.IsPublic = *req.IsPublic
	} else {
		a.IsPublic = false
	}
	if req.IsMarketplace != nil {
		a.IsMarketplace = *req.IsMarketplace
	} else {
		a.IsMarketplace = false
	}

	if err := a.Update(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

// patchAgent updates only fields that are present in the body (PATCH). Omitted fields are left unchanged.
func patchAgent(c *gin.Context) {
	id := c.Param("id")
	a, err := models.GetAgentByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	var req patchAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if req.Name.Present {
		a.Name = ""
		if req.Name.Value != nil {
			a.Name = *req.Name.Value
		}
	}
	if req.Description.Present {
		a.Description = req.Description.Value
	}
	if req.Personality.Present {
		a.Personality = req.Personality.Value
	}
	if req.Intro.Present {
		if req.Intro.Value != nil && strings.TrimSpace(*req.Intro.Value) != "" {
			a.Intro = req.Intro.Value
		} else {
			a.Intro = nil
		}
	}
	if req.IntroOptions.Present {
		options, parseErr := parseAndValidateAgentIntroOptions(req.IntroOptions.Value)
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": parseErr.Error()})
			return
		}
		a.IntroOptions = options
	}
	if req.IsStock.Present {
		a.IsStock = req.IsStock.Value
	}
	if req.IsPublic.Present {
		a.IsPublic = req.IsPublic.Value
	}
	if req.IsMarketplace.Present {
		a.IsMarketplace = req.IsMarketplace.Value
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

func parseAndValidateAgentIntroOptions(raw *json.RawMessage) ([]models.AgentIntroOption, error) {
	if raw == nil {
		return nil, nil
	}
	if string(*raw) == "null" {
		return nil, nil
	}
	var options []models.AgentIntroOption
	if err := json.Unmarshal(*raw, &options); err != nil {
		return nil, fmt.Errorf("intro_options must be a valid JSON array")
	}
	for i := range options {
		options[i].Text = strings.TrimSpace(options[i].Text)
		options[i].Label = strings.TrimSpace(options[i].Label)
		options[i].Prompt = strings.TrimSpace(options[i].Prompt)
		if options[i].Text == "" || options[i].Prompt == "" {
			return nil, fmt.Errorf("intro_options[%d] requires non-empty text, label, and prompt", i)
		}
	}
	return options, nil
}
