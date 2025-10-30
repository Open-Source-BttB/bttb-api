package routes

import (
	"bttb/models"
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
)

// listFolders lists folders for an agent under a given parent (root if absent)
func listFolders(c *gin.Context) {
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

	agentID := c.Query("agent_id")
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id is required"})
		return
	}
	parentID := c.Query("parent_id")
	var parentPtr *string
	if parentID != "" {
		parentPtr = &parentID
	}

	folders, err := models.ListFolders(userID, agentID, parentPtr)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, folders)
}

// listFolderContent lists folders and conversations under a given parent (root if absent)
func listFolderContent(c *gin.Context) {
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

	agentID := c.Param("id")
	if c.Query("is_alias") == "true" {
		resolved, err := models.ResolveAlias("agent", agentID)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Agent alias not found"})
			return
		} else if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		agentID = resolved
	}

	parentID := c.Query("parent_id")
	var parentPtr *string
	if parentID != "" {
		parentPtr = &parentID
	}

	content, err := models.GetFolderContent(userID, agentID, parentPtr)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, content)
}

type upsertFolderRequest struct {
	AgentID  string  `json:"agent_id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parent_id"`
}

// createFolder creates a folder under parent (or root if none)
func createFolder(c *gin.Context) {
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

	var req upsertFolderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if req.AgentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id is required"})
		return
	}
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	f := &models.ChatFolder{UserID: userID, AgentID: req.AgentID, Name: req.Name}
	if req.ParentID != nil && *req.ParentID != "" {
		f.ParentID = req.ParentID
	}
	if err := f.Save(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, f)
}

// updateFolder renames a folder
func updateFolder(c *gin.Context) {
	folderID := c.Param("folder_id")
	var req upsertFolderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	f := &models.ChatFolder{ID: folderID, Name: req.Name}
	if err := f.UpdateName(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, f)
}

type moveFolderRequest struct {
	ParentID *string `json:"parent_id"`
}

// moveFolderToParent moves a folder under a new parent or to root if parent_id is null/not provided
func moveFolderToParent(c *gin.Context) {
	folderID := c.Param("folder_id")
	var req moveFolderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// allow empty body -> move to root
		req.ParentID = nil
	}

	f := &models.ChatFolder{ID: folderID}
	if err := f.MoveToParent(req.ParentID); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusOK)
}

// deleteFolder deletes a folder
func deleteFolder(c *gin.Context) {
	folderID := c.Param("folder_id")
	f := &models.ChatFolder{ID: folderID}
	if err := f.Delete(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusNoContent)
}
