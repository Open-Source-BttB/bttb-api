package routes

import (
	"bttb/db"
	"bttb/models"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// getConversation returns a chat conversation by id
func getConversation(c *gin.Context) {
	id := c.Param("id")
	conv, err := models.GetChatConversationByID(id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	// Attach agent details if available
	agent, err := models.GetAgentByID(conv.AgentID)
	log.Println("agent: ", agent, err)
	if err != nil && err != sql.ErrNoRows {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}
	if err == nil {
		conv.Agent = agent
	}

	c.JSON(http.StatusOK, conv)
}

// listConversations returns recent conversations for the authenticated user
func listConversations(c *gin.Context) {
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

	log.Println("userID", userID)

	// optional filters
	agentID := c.Query("agent_id")
	limit := 50
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}

	var (
		items []models.ChatConversation
		err   error
	)
	if agentID != "" {
		items, err = models.GetAgentConversations(userID, agentID, limit)
	} else {
		items, err = models.GetChatConversationsByUserID(userID, limit)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}
	c.JSON(http.StatusOK, items)
}

type upsertConversationRequest struct {
	Name     string           `json:"name"`
	AgentID  *string          `json:"agent_id"`
	FolderID *string          `json:"folder_id"`
	Metadata *json.RawMessage `json:"metadata"`
}

// createConversation creates a new conversation for the authenticated user
func createConversation(c *gin.Context) {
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

	var req upsertConversationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	// agent_id is required by DB schema (NOT NULL)
	if req.AgentID == nil || *req.AgentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id is required"})
		return
	}

	conv := &models.ChatConversation{UserID: userID, Name: req.Name, AgentID: *req.AgentID}
	if req.FolderID != nil {
		conv.FolderID = req.FolderID
	}
	if req.Metadata != nil {
		// req.Metadata is already raw JSON; validate and assign directly
		if json.Valid(*req.Metadata) {
			conv.Metadata = *req.Metadata
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "metadata must be valid JSON"})
			return
		}
	}
	// Start transaction to create conversation and optional intro message atomically
	tx, err := db.DB.Begin()
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()

	if err := conv.SaveTx(tx); err != nil {
		_ = tx.Rollback()
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	// If agent has an intro, create a first assistant message with that content
	agent, err := models.GetAgentByID(conv.AgentID)
	if err == nil && agent != nil && agent.Intro != nil && *agent.Intro != "" {
		msg := &models.ChatMessage{
			ConversationID: conv.ID,
			Role:           "assistant",
			Content:        *agent.Intro,
		}
		if err := msg.SaveTx(tx); err != nil {
			_ = tx.Rollback()
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	// Return the full created conversation
	c.JSON(http.StatusCreated, conv)
}

// updateConversation updates name/agent/folder for a conversation by id
func updateConversation(c *gin.Context) {
	id := c.Param("id")
	var req upsertConversationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	conv, err := models.GetChatConversationByID(id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	if req.Name != "" {
		conv.Name = req.Name
	}
	if req.AgentID != nil {
		conv.AgentID = *req.AgentID
	}
	if req.FolderID != nil {
		conv.FolderID = req.FolderID
	}
	if err := conv.Update(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update conversation"})
		return
	}
	c.JSON(http.StatusOK, conv)
}

// deleteConversation deletes a conversation by id
func deleteConversation(c *gin.Context) {
	id := c.Param("id")
	conv := &models.ChatConversation{ID: id}
	if err := conv.Delete(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete conversation"})
		return
	}
	c.Status(http.StatusNoContent)
}

type moveConversationRequest struct {
	FolderID *string `json:"folder_id"`
}

// moveConversationToFolder moves a conversation under a new folder or to root if folder_id is null/not provided
func moveConversationToFolder(c *gin.Context) {
	id := c.Param("id")
	var req moveConversationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// allow empty body -> move to root
		req.FolderID = nil
	}

	conv := &models.ChatConversation{ID: id}
	if err := conv.MoveToFolder(req.FolderID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to move conversation"})
		return
	}
	c.Status(http.StatusOK)
}
