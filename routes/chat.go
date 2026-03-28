package routes

import (
	googlegenai "bttb/ai/clients/googlegenai"
	"bttb/ai/clients/openai"
	"bttb/ai/core"
	"bttb/ai/core/agent"
	"bttb/ai/core/agent/bootstrap"
	"bttb/ai/core/memory/psql"
	"bttb/models"
	"bttb/services"
	"bttb/tools"
	"bttb/utils"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/logr"
	"github.com/go-logr/zapr"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// ChatRequest represents the request body for chat endpoint
type ChatRequest struct {
	Text      string `json:"text"`
	MessageID int64  `json:"message_id"`
}

// Message represents a chat message
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

var toolDefs = []struct {
	Name        string
	Description string
	Fn          interface{}
	JSONSchema  string
}{
	// {
	// 	Name:        tools.CalculatorToolName,
	// 	Description: tools.CalculatorToolDescription,
	// 	Fn:          tools.Calculator,
	// 	JSONSchema:  tools.CalculatorJSONSchema,
	// },
	{
		Name:        tools.WeatherToolName,
		Description: tools.WeatherToolDescription,
		Fn:          tools.Weather,
		JSONSchema:  tools.WeatherJSONSchema,
	},
	{
		Name:        tools.MemoryToolName,
		Description: tools.MemoryToolDescription,
		Fn:          tools.StoreMemory,
		JSONSchema:  tools.MemoryJSONSchema,
	},
	{
		Name:        tools.SearchYouTubeContentToolName,
		Description: tools.SearchYouTubeContentToolDescription,
		Fn:          tools.SearchYouTubeContent,
		JSONSchema:  tools.SearchYouTubeContentJSONSchema,
	},
}

// turnResponse handles chat requests and streams responses
// @param c *gin.Context
// @return The chat response
// @return An error if the chat request fails
func turnResponse(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	log.Printf("Received request: %+v", req)

	ctx := c.Request.Context()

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

	persistReasoning := models.GetUserPreferenceBool(userID, models.UserPrefPersistReasoningKey, false)

	conversation, err := models.GetChatConversationByID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	}
	if conversation.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this conversation"})
		return
	}

	// Attach ids for tools (e.g., store_memory) to consume via context
	ctx = context.WithValue(ctx, "user_id", userID)
	ctx = context.WithValue(ctx, "agent_id", conversation.AgentID)
	ctx = context.WithValue(ctx, "conversation_id", conversation.ID)

	// Create logger
	config := zap.NewDevelopmentConfig()
	config.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	zLogger, err := config.Build()
	if err != nil {
		log.Printf("Error creating logger: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create logger"})
		return
	}
	logger := zapr.NewLogger(zLogger)

	// Resolve model and provider for this agent
	modelParams, err := models.ResolveModelParamsForAgent(conversation.AgentID)
	if err != nil {
		log.Printf("Error resolving model parameters: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to resolve model configuration"})
		return
	}

	var paramMap map[string]interface{}
	if modelParams != nil && modelParams.Parameters != nil {
		if err := json.Unmarshal(modelParams.Parameters, &paramMap); err != nil {
			log.Printf("Failed to unmarshal model parameters: %v", err)
			// ignore error, leave paramMap empty
		}
	}

	// Create provider based on resolved provider name
	var provider core.Provider
	provider, err = createProviderFromConfig(ctx, modelParams, &logger)
	if err != nil {
		log.Printf("Error creating provider: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to create provider: %v", err)})
		return
	}

	// Build system prompt/instructions using shared service
	systemPrompt, err := services.BuildConversationInstructions(userID, conversation, models.AgentAudioModeSTT)
	if err != nil {
		log.Printf("Error building conversation instructions: %v", err)
	}

	myAgent, err := agent.NewAgent(
		bootstrap.WithProvider(provider),
		bootstrap.WithParameters(paramMap),
		bootstrap.WithLogger(&logger),
		bootstrap.WithMemory(psql.NewPostgresMemoryBackend(conversation.ID)),
		bootstrap.WithSystemPrompt(systemPrompt),
	)
	if err != nil {
		log.Printf("Error creating agent: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create agent"})
		return
	}

	for _, tool := range toolDefs {
		wrapped, err := core.WrapToolFunction(tool.Fn)
		if err != nil {
			logger.V(0).Error(err, "could not wrap tool function", err)
			return
		}
		err = myAgent.AddTool(&core.Tool{
			Name:                tool.Name,
			Description:         tool.Description,
			WrappedToolFunction: wrapped,
			JSONSchema:          []byte(tool.JSONSchema),
		})
		if err != nil {
			logger.V(0).Error(err, "adding agent tool unsuccessful", err)
			return
		}
	}

	agentOps := []agent.RunOptionFunc{
		agent.WithConversationID(conversation.ID),
	}
	if req.MessageID != 0 {
		agentOps = append(agentOps, agent.WithRetry(req.MessageID))
	}
	if req.Text != "" {
		agentOps = append(agentOps, agent.WithInput(req.Text))
	}
	result := myAgent.RunStream(ctx, agentOps...)

	// Set streaming headers
	c.Header("Content-Type", "text/event-stream") // or "application/json"
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	// For Nginx/Cloudflare, often need: X-Accel-Buffering: no
	c.Header("X-Accel-Buffering", "no")

	c.Writer.WriteHeader(http.StatusOK)

	// Use shared SSE helper from routes/sse.go

	var rp *chatReasoningPersist
	if persistReasoning {
		rp = newChatReasoningPersist(userID, conversation.ID)
	}

	// Local copies so we can nil them out when closed
	deltaChan := result.DeltaChan
	partChan := result.PartChan
	errChan := result.ErrChan
	aggCh := rp.aggChannel(result)

	for deltaChan != nil || partChan != nil || errChan != nil || aggCh != nil {
		select {
		case <-ctx.Done():
			// client disconnected
			return

		case _, ok := <-aggCh:
			if !ok {
				aggCh = nil
				break
			}
			rp.onAggSnapshot()

		case part, ok := <-partChan:
			if !ok {
				partChan = nil
			} else if part != nil {
				rp.onReasoningPartDone(part)
				WriteSSE(c, part.Type, part)
			}

		case delta, ok := <-deltaChan:
			if !ok {
				deltaChan = nil
			} else if delta != nil {
				WriteSSE(c, delta.Type, delta)
			}

		case err, ok := <-errChan:
			if !ok {
				errChan = nil
			} else if err != nil {
				log.Printf("Error: %v", err)
				WriteSSE(c, "error", gin.H{"message": err.Error()})
				return
			}
		}
	}

	rp.flushFinal()

	// Signal completion
	WriteSSE(c, "response.completed", gin.H{"ok": true})
}

// createProviderFromConfig creates the appropriate AI provider based on the resolved model configuration
func createProviderFromConfig(ctx context.Context, modelParams *models.ResolvedAiModelConfig, logger *logr.Logger) (core.Provider, error) {
	if modelParams == nil {
		return nil, fmt.Errorf("model configuration is nil")
	}

	providerName := strings.ToLower(modelParams.ProviderName)

	switch providerName {
	case "openai":
		apiKey := utils.GetEnv("OPENAI_API_KEY", "")
		if apiKey == "" {
			return nil, fmt.Errorf("OPENAI_API_KEY not configured")
		}
		provider := openai.NewProvider(&openai.ProviderOpts{
			Logger: logger,
			APIKey: apiKey,
		})
		if err := provider.UseModel(ctx, &core.Model{ID: modelParams.ModelID}); err != nil {
			return nil, fmt.Errorf("failed to set OpenAI model: %w", err)
		}
		return provider, nil

	case "google", "gemini", "googlegenai":
		// Uses GEMINI_API_KEY environment variable
		apiKey := utils.GetEnv("GEMINI_API_KEY", "")
		if apiKey == "" {
			return nil, fmt.Errorf("GEMINI_API_KEY not configured")
		}
		provider := googlegenai.NewProvider(&googlegenai.ProviderOpts{
			Logger: logger,
		})
		if err := provider.UseModel(ctx, &core.Model{ID: modelParams.ModelID}); err != nil {
			return nil, fmt.Errorf("failed to set Google model: %w", err)
		}
		return provider, nil

	default:
		return nil, fmt.Errorf("unsupported provider: %s", modelParams.ProviderName)
	}
}

// implement a saveMessage to chat_messages table
func saveMessage(c *gin.Context) {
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
	m := &models.ChatMessage{
		ConversationID: conversationID,
		Role:           body.Role,
		Content:        body.Content,
		Metadata:       body.Metadata,
	}
	if err := m.Save(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save message"})
		return
	}
	c.JSON(http.StatusCreated, m)
}
