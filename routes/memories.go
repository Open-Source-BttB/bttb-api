package routes

import (
	"bttb/models"
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// createMemoryRequest represents the request body for creating a memory
type createMemoryRequest struct {
	Memory         string  `json:"memory" binding:"required"`
	AgentID        *string `json:"agent_id"`
	ConversationID *string `json:"conversation_id"`
}

// updateMemoryRequest represents the request body for updating a memory
type updateMemoryRequest struct {
	Memory string `json:"memory" binding:"required"`
}

// listMemories retrieves memories based on level filter (user/agent/conversation)
// @route GET /memories
// @query level - memory level: "user", "agent", or "conversation"
// @query agent_id - agent UUID (required for agent and conversation levels)
// @query conversation_id - conversation UUID (required for conversation level)
// @query limit - max number of memories to return (default: 50)
func listMemories(c *gin.Context) {
	// Get authenticated user ID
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

	// Parse query parameters
	level := c.DefaultQuery("level", "user")
	agentID := c.Query("agent_id")
	conversationID := c.Query("conversation_id")
	limitStr := c.DefaultQuery("limit", "50")
	offsetStr := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200 // Cap at 200
	}
	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	// Validate level parameter
	if level != "user" && level != "agent" && level != "conversation" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid level. Must be 'user', 'agent', or 'conversation'"})
		return
	}

	switch level {
	case "user":
		// User level: agent_id and conversation_id are both NULL

	case "agent":
		// Agent level: agent_id matches, conversation_id is NULL
		if agentID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id is required for agent level"})
			return
		}

	case "conversation":
		// Conversation level: conversation_id matches
		if conversationID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "conversation_id is required for conversation level"})
			return
		}
	}

	// Execute query
	items, err := models.ListMemories(userID, level, agentID, conversationID, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch memories"})
		return
	}

	c.JSON(http.StatusOK, items)
}

// searchMemories searches user's memories by text
// @route GET /memories/search
// @query query - text to search (required)
// @query limit - max number of memories to return (default: 50)
// @query offset - pagination offset (default: 0)
func searchMemories(c *gin.Context) {
	// Get authenticated user ID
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

	queryText := c.Query("query")
	if strings.TrimSpace(queryText) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query is required"})
		return
	}

	limitStr := c.DefaultQuery("limit", "50")
	offsetStr := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	items, err := models.SearchMemories(userID, queryText, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to search memories"})
		return
	}

	c.JSON(http.StatusOK, items)
}

// createMemory creates a new memory
// @route POST /memories
func createMemory(c *gin.Context) {
	// Get authenticated user ID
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

	// Parse request body
	var req createMemoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate memory content
	if len(req.Memory) > 4000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Memory content too long (max 4000 characters)"})
		return
	}

	// Insert memory
	memory, err := models.CreateMemory(userID, req.AgentID, req.ConversationID, req.Memory)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create memory"})
		return
	}

	c.JSON(http.StatusCreated, memory)
}

// updateMemory updates an existing memory
// @route PATCH /memories/:id
func updateMemory(c *gin.Context) {
	// Get authenticated user ID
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

	// Get memory ID from URL
	memoryIDStr := c.Param("id")
	memoryID, err := strconv.ParseInt(memoryIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid memory ID"})
		return
	}

	// Parse request body
	var req updateMemoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate memory content
	if len(req.Memory) > 4000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Memory content too long (max 4000 characters)"})
		return
	}

	// Update memory (only if it belongs to the authenticated user)
	memory, err := models.UpdateMemory(memoryID, userID, req.Memory)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Memory not found or you don't have permission to update it"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update memory"})
		return
	}

	c.JSON(http.StatusOK, memory)
}

// deleteMemory deletes a memory
// @route DELETE /memories/:id
func deleteMemory(c *gin.Context) {
	// Get authenticated user ID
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

	// Get memory ID from URL
	memoryIDStr := c.Param("id")
	memoryID, err := strconv.ParseInt(memoryIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid memory ID"})
		return
	}

	// Delete memory (only if it belongs to the authenticated user)
	err = models.DeleteMemory(memoryID, userID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Memory not found or you don't have permission to delete it"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete memory"})
		return
	}
	c.Status(http.StatusNoContent)
}

// deleteAllMemories deletes all memories for the authenticated user
// @route DELETE /memories
func deleteAllMemories(c *gin.Context) {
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

	if err := models.DeleteAllMemories(userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete memories"})
		return
	}

	c.Status(http.StatusNoContent)
}
