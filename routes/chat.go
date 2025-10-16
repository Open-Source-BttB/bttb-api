package routes

import (
	"bttb/ai/clients/openai"
	openaiModels "bttb/ai/clients/openai/models"
	"bttb/ai/core"
	"bttb/ai/core/agent"
	"bttb/ai/core/agent/bootstrap"
	"bttb/ai/core/memory/psql"
	"bttb/models"
	"bttb/tools"
	"bttb/utils"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/zapr"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// ChatRequest represents the request body for chat endpoint
type ChatRequest struct {
	Input      string                 `json:"input"`
	Messages   []Message              `json:"messages"`
	ToolsState map[string]interface{} `json:"toolsState"`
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

	// Get OpenAI API key from environment
	apiKey := utils.GetEnv("OPENAI_API_KEY", "")
	if apiKey == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "OpenAI API key not configured"})
		return
	}

	ctx := c.Request.Context()

	// Create logger for OpenAI provider
	config := zap.NewDevelopmentConfig()
	config.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	zLogger, err := config.Build()
	if err != nil {
		log.Printf("Error creating logger: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create logger"})
		return
	}
	logger := zapr.NewLogger(zLogger)

	// Create OpenAI provider
	provider := openai.NewProvider(&openai.ProviderOpts{
		Logger: &logger,
		APIKey: apiKey,
	})

	// Set model
	err = provider.UseModel(ctx, openaiModels.GPT5)
	// err = provider.UseModel(ctx, models.GPT4_1)
	if err != nil {
		log.Printf("Error setting model: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to set model"})
		return
	}

	// Create a new agent with Postgres-backed memory
	myAgent, err := agent.NewAgent(
		bootstrap.WithProvider(provider),
		bootstrap.WithLogger(&logger),
		bootstrap.WithMemory(psql.NewPostgresMemoryBackend()),
		// bootstrap.WithMaxMemoryWindowContext(100),
		// bootstrap.WithSystemPrompt(templates.CombineRules(templates.DrCiraPrompt, templates.FormattingRules)),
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
	if err != nil {
		logger.V(0).Error(err, "adding agent tool unsuccessful", err)
		return
	}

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

	// TO BE removed
	conversation := &models.ChatConversation{
		UserID: userID,
		Title:  "New Conversation",
	}
	if err = conversation.Save(); err != nil {
		log.Printf("Error saving conversation: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save conversation"})
		return
	}
	if err != nil {
		log.Printf("Error saving conversation: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save conversation"})
		return
	}

	result := myAgent.RunStream(
		ctx,
		agent.WithInput(req.Input),
		agent.WithConversationID(conversation.ID),
	)

	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	// Helper to write SSE with optional named event and JSON payload
	writeSSE := func(event string, payload interface{}) {
		sseJSON, _ := json.Marshal(map[string]interface{}{
			"event": event,
			"data":  payload,
		})

		fmt.Fprintf(c.Writer, "data: %s\n\n", string(sseJSON))
		if f, ok := c.Writer.(http.Flusher); ok {
			f.Flush()
		}
	}

	// Local copies so we can nil them out when closed
	deltaChan := result.DeltaChan
	partChan := result.PartChan
	errChan := result.ErrChan

	for deltaChan != nil || partChan != nil || errChan != nil {
		select {
		case <-ctx.Done():
			// client disconnected
			return

		case part, ok := <-partChan:
			if !ok {
				partChan = nil
			} else if part != nil {
				writeSSE(part.Type, part)
			}

		case delta, ok := <-deltaChan:
			if !ok {
				deltaChan = nil
			} else if delta != nil {
				writeSSE(delta.Type, delta)
			}

		case err, ok := <-errChan:
			if !ok {
				errChan = nil
			} else if err != nil {
				log.Printf("Error: %v", err)
				writeSSE("error", gin.H{"message": err.Error()})
				return
			}
		}
	}

	// Signal completion
	writeSSE("response.completed", gin.H{"ok": true})
}
