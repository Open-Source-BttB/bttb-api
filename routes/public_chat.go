package routes

import (
	"bttb/ai/core"
	"bttb/ai/core/agent"
	"bttb/ai/core/agent/bootstrap"
	"bttb/ai/core/memory/psql"
	"bttb/middlewares"
	"bttb/models"
	"bttb/services"
	"bttb/tools"
	"bttb/utils"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/zapr"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var publicToolDefs = []struct {
	Name        string
	Description string
	Fn          interface{}
	JSONSchema  string
}{
	{
		Name:        tools.WeatherToolName,
		Description: tools.WeatherToolDescription,
		Fn:          tools.Weather,
		JSONSchema:  tools.WeatherJSONSchema,
	},
}

func registerPublicChatRoutes(server *gin.Engine) {
	public := server.Group("/public")
	public.Use(middlewares.GuestSession)

	public.GET("/agent", getPublicDemoAgent)
	public.POST("/conversations", createPublicConversation)
	public.GET("/conversations/:id", getPublicConversation)
	public.GET("/conversations/:id/messages", listPublicMessages)
	public.POST("/conversations/:id/save-message", savePublicMessage)
	public.POST("/conversations/:id/turn-response", middlewares.GuestThrottle, publicTurnResponse)
	public.POST("/audio/realtime/session", middlewares.GuestThrottle, createPublicRealtimeSession)
	public.POST("/audio/tts/stream", middlewares.GuestThrottle, streamPublicTTS)

	public.GET("/ai/providers", listAIProviders)
	public.GET("/ai/models", listAIModels)
	public.GET("/ai/model-configs/default", getPlatformDefaultModelConfig)
	public.GET("/ai/model-configs/agent/:agent_id", getPublicAgentModelConfig)

	public.GET("/agent-voices", listAgentVoices)
	public.GET("/agent-vibes", listAgentVibes)
	public.GET("/agents/:id/audio-profile", getPublicAgentAudioProfile)
}

func guestIDFromContext(c *gin.Context) (string, bool) {
	v, ok := c.Get(middlewares.GuestIDKey)
	if !ok {
		return "", false
	}
	id, ok := v.(string)
	return id, ok && id != ""
}

func assertGuestOwnsConversation(c *gin.Context, conv *models.GuestChatConversation) bool {
	guestID, ok := guestIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Guest session required"})
		return false
	}
	if conv.GuestSessionID != guestID {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this conversation"})
		return false
	}
	return true
}

func getPublicDemoAgent(c *gin.Context) {
	agent, err := models.GetDemoAgent()
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No demo agent configured"})
		return
	}
	c.JSON(http.StatusOK, agent)
}

func createPublicConversation(c *gin.Context) {
	guestID, ok := guestIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Guest session required"})
		return
	}

	var req upsertConversationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if req.AgentID == nil || *req.AgentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id is required"})
		return
	}

	if !models.IsDemoAgent(*req.AgentID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Agent not available for trial"})
		return
	}
	agent, err := models.GetAgentByID(*req.AgentID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	var metadata json.RawMessage
	if req.Metadata != nil && json.Valid(*req.Metadata) {
		metadata = *req.Metadata
	}

	conv, created, err := models.GetOrCreateGuestChatConversation(guestID, *req.AgentID, req.Name, metadata)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}

	if created && agent.Intro != nil && strings.TrimSpace(*agent.Intro) != "" {
		msg := &models.GuestChatMessage{
			GuestConversationID: conv.ID,
			Role:                "assistant",
			Content:             *agent.Intro,
		}
		if err := msg.Save(); err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
	}

	conv.Agent = agent
	if created {
		c.JSON(http.StatusCreated, conv)
		return
	}
	c.JSON(http.StatusOK, conv)
}

func getPublicConversation(c *gin.Context) {
	conv, err := models.GetGuestChatConversationByID(c.Param("id"))
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Server error"})
		return
	}
	if !assertGuestOwnsConversation(c, conv) {
		return
	}
	if ag, aerr := models.GetAgentByID(conv.AgentID); aerr == nil {
		conv.Agent = ag
	}
	c.JSON(http.StatusOK, conv)
}

func savePublicMessage(c *gin.Context) {
	conversationID := c.Param("id")
	var body struct {
		Role     string         `json:"role" binding:"required"`
		Content  string         `json:"content"`
		Metadata *core.Metadata `json:"metadata"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	conv, err := models.GetGuestChatConversationByID(conversationID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !assertGuestOwnsConversation(c, conv) {
		return
	}

	if !models.IsDemoAgent(conv.AgentID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Agent not available for trial"})
		return
	}

	role := strings.TrimSpace(body.Role)
	countsAsTrialExchange := strings.EqualFold(role, "assistant") && strings.TrimSpace(body.Content) != ""

	guestID, ok := guestIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Guest session required"})
		return
	}

	if countsAsTrialExchange {
		if _, ok := middlewares.EnsureGuestTrialCapacity(c, guestID); !ok {
			return
		}
	}

	m := &models.GuestChatMessage{
		GuestConversationID: conversationID,
		Role:                body.Role,
		Content:             body.Content,
		Metadata:            body.Metadata,
	}
	if err := m.Save(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save message"})
		return
	}

	if countsAsTrialExchange {
		tokens := utils.EstimateTokens(body.Content)
		if err := models.IncrementGuestSessionUsage(guestID, tokens); err != nil {
			log.Printf("savePublicMessage: failed to update guest usage: %v", err)
		} else if fresh, err := models.GetGuestSessionByID(guestID); err == nil {
			middlewares.SetGuestRemainingHeaders(c, fresh)
		}
	}

	c.JSON(http.StatusCreated, m)
}

func listPublicMessages(c *gin.Context) {
	conversationID := c.Param("id")
	conv, err := models.GetGuestChatConversationByID(conversationID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !assertGuestOwnsConversation(c, conv) {
		return
	}

	items, err := models.ListGuestChatMessagesByConversation(conversationID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}

func publicTurnResponse(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if strings.TrimSpace(req.Text) == "" && req.MessageID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "text is required"})
		return
	}

	guestID, ok := guestIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Guest session required"})
		return
	}

	conversation, err := models.GetGuestChatConversationByID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	}
	if !assertGuestOwnsConversation(c, conversation) {
		return
	}

	if !models.IsDemoAgent(conversation.AgentID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Agent not available for trial"})
		return
	}

	ctx := c.Request.Context()
	ctx = context.WithValue(ctx, "skip_conversation_summary", true)
	ctx = context.WithValue(ctx, "guest_id", guestID)
	ctx = context.WithValue(ctx, "agent_id", conversation.AgentID)
	ctx = context.WithValue(ctx, "conversation_id", conversation.ID)

	config := zap.NewDevelopmentConfig()
	config.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	zLogger, err := config.Build()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create logger"})
		return
	}
	logger := zapr.NewLogger(zLogger)

	modelParams, err := models.ResolveModelParamsForAgent(conversation.AgentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to resolve model configuration"})
		return
	}

	var paramMap map[string]interface{}
	if modelParams != nil && modelParams.Parameters != nil {
		if err := json.Unmarshal(modelParams.Parameters, &paramMap); err != nil {
			log.Printf("Failed to unmarshal model parameters: %v", err)
		}
	}
	paramMap = capGuestOutputTokens(paramMap)

	provider, err := createProviderFromConfig(ctx, modelParams, &logger)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to create provider: %v", err)})
		return
	}

	guestConv := &models.ChatConversation{ID: conversation.ID, AgentID: conversation.AgentID}
	systemPrompt, err := services.BuildGuestConversationInstructions(guestConv)
	if err != nil {
		log.Printf("Error building guest instructions: %v", err)
	}

	myAgent, err := agent.NewAgent(
		bootstrap.WithProvider(provider),
		bootstrap.WithParameters(paramMap),
		bootstrap.WithLogger(&logger),
		bootstrap.WithMemory(psql.NewGuestPostgresMemoryBackend(conversation.ID)),
		bootstrap.WithSystemPrompt(systemPrompt),
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create agent"})
		return
	}

	for _, tool := range publicToolDefs {
		wrapped, err := core.WrapToolFunction(tool.Fn)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to configure tools"})
			return
		}
		if err := myAgent.AddTool(&core.Tool{
			Name:                tool.Name,
			Description:         tool.Description,
			WrappedToolFunction: wrapped,
			JSONSchema:          []byte(tool.JSONSchema),
		}); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add tool"})
			return
		}
	}

	agentOps := []agent.RunOptionFunc{agent.WithConversationID(conversation.ID)}
	if req.MessageID != 0 {
		agentOps = append(agentOps, agent.WithRetry(req.MessageID))
	}
	if req.Text != "" {
		agentOps = append(agentOps, agent.WithInput(req.Text))
	}
	result := myAgent.RunStream(ctx, agentOps...)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	var assistantText strings.Builder
	deltaChan := result.DeltaChan
	partChan := result.PartChan
	errChan := result.ErrChan

	for deltaChan != nil || partChan != nil || errChan != nil {
		select {
		case <-ctx.Done():
			return
		case part, ok := <-partChan:
			if !ok {
				partChan = nil
			} else if part != nil {
				WriteSSE(c, part.Type, part)
			}
		case delta, ok := <-deltaChan:
			if !ok {
				deltaChan = nil
			} else if delta != nil {
				appendGuestStreamText(&assistantText, delta)
				WriteSSE(c, delta.Type, delta)
			}
		case err, ok := <-errChan:
			if !ok {
				errChan = nil
			} else if err != nil {
				WriteSSE(c, "error", gin.H{"message": err.Error()})
				return
			}
		}
	}

	tokens := utils.EstimateTokens(req.Text) + utils.EstimateTokens(assistantText.String())
	if err := models.IncrementGuestSessionUsage(guestID, tokens); err != nil {
		log.Printf("publicTurnResponse: failed to update guest usage: %v", err)
	}

	if rem, exists := c.Get(middlewares.GuestRemainingKey); exists {
		if n, ok := rem.(int); ok {
			remaining := n - 1
			if remaining < 0 {
				remaining = 0
			}
			c.Header("X-Guest-Remaining", strconv.Itoa(remaining))
		}
	}

	WriteSSE(c, "response.completed", gin.H{"ok": true})
}

// capGuestOutputTokens applies the guest trial per-reply output limit (max_output_tokens setting).
func capGuestOutputTokens(paramMap map[string]interface{}) map[string]interface{} {
	if paramMap == nil {
		paramMap = make(map[string]interface{})
	}
	paramMap["max_output_tokens"] = int64(models.GuestMaxOutputTokens())
	return paramMap
}

func appendGuestStreamText(buf *strings.Builder, delta interface{}) {
	if delta == nil {
		return
	}
	switch v := delta.(type) {
	case map[string]interface{}:
		if s, ok := v["content"].(string); ok {
			buf.WriteString(s)
		}
	case *core.Delta:
		if v != nil && v.Delta != "" {
			buf.WriteString(v.Delta)
		}
	default:
		if b, err := json.Marshal(delta); err == nil {
			var m map[string]interface{}
			if json.Unmarshal(b, &m) == nil {
				if s, ok := m["content"].(string); ok {
					buf.WriteString(s)
				}
				if data, ok := m["data"].(map[string]interface{}); ok {
					if s, ok := data["content"].(string); ok {
						buf.WriteString(s)
					}
				}
			}
		}
	}
}
