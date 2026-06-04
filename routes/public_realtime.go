package routes

import (
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"bttb/models"
	"bttb/services"
	"bttb/tools"
)

// Guest trial realtime: same request body as POST /audio/realtime/session, fewer tools, guest conversation only.
var guestRealtimeToolDefs = []realtimeToolSpec{
	{
		Name:        tools.WeatherToolName,
		Description: tools.WeatherToolDescription,
		JSONSchema:  tools.WeatherJSONSchema,
	},
}

func createPublicRealtimeSession(c *gin.Context) {
	var req realtimeSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if _, ok := guestIDFromContext(c); !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Guest session required"})
		return
	}

	conversationID := strings.TrimSpace(req.ConversationID)
	if conversationID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "conversation_id is required"})
		return
	}

	conv, err := models.GetGuestChatConversationByID(conversationID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	}
	if !assertGuestOwnsConversation(c, conv) {
		return
	}
	if !models.IsDemoAgent(conv.AgentID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Agent not available for trial"})
		return
	}

	agentID := strings.TrimSpace(conv.AgentID)
	if aid := strings.TrimSpace(req.AgentID); aid != "" && aid != agentID {
		c.JSON(http.StatusForbidden, gin.H{"error": "agent_id must match the demo conversation agent"})
		return
	}

	guestConv := &models.ChatConversation{ID: conv.ID, AgentID: conv.AgentID}
	instructions, err := services.BuildGuestConversationInstructions(guestConv)
	if err != nil {
		log.Printf("public realtime: build instructions: %v", err)
	}

	sess, err := buildRealtimeSession(c, req, instructions, agentID, guestRealtimeToolDefs)
	if err != nil {
		return
	}

	respondRealtimeClientSecret(c, sess)
}
