package routes

import (
	"bttb/models"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// POST /related-video/progress
// Body: { yt_video_id, conversation_id, event: [ready|start|q_25|q_50|q_75|complete] }
// Requires authentication (user_id from context)
func upsertRelatedVideoProgress(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var body struct {
		YtVideoID      string `json:"yt_video_id" binding:"required"`
		ConversationID string `json:"conversation_id" binding:"required"`
		Event          string `json:"event" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	body.YtVideoID = strings.TrimSpace(body.YtVideoID)
	body.ConversationID = strings.TrimSpace(body.ConversationID)
	if body.YtVideoID == "" || body.ConversationID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "yt_video_id and conversation_id are required"})
		return
	}

	event := strings.ToLower(strings.TrimSpace(body.Event))
	readyVal, startVal, q25Val, q50Val, q75Val, completeVal := 0, 0, 0, 0, 0, 0
	switch event {
	case "ready":
		readyVal = 1
	case "start":
		startVal = 1
	case "q_25":
		q25Val = 1
	case "q_50":
		q50Val = 1
	case "q_75":
		q75Val = 1
	case "complete":
		completeVal = 1
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event"})
		return
	}

	err := models.UpsertYoutubeRVProgress(models.YoutubeRVTracking{
		UserID:         userID,
		YtVideoID:      body.YtVideoID,
		ConversationID: body.ConversationID,
		Ready:          readyVal,
		Start:          startVal,
		Q25:            q25Val,
		Q50:            q50Val,
		Q75:            q75Val,
		Complete:       completeVal,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
