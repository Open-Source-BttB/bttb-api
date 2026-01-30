package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bttb/ai/core"

	"github.com/go-logr/logr"
	"google.golang.org/genai"
)

// GoogleGenAIClient wraps the new Google GenAI SDK client
type GoogleGenAIClient struct {
	client *genai.Client
	model  string
	logger *logr.Logger
}

// NewClient creates a new Google GenAI client using the GEMINI_API_KEY environment variable
func NewClient(ctx context.Context, logger *logr.Logger) (*GoogleGenAIClient, error) {
	client, err := genai.NewClient(ctx, nil) // Uses GEMINI_API_KEY env var
	if err != nil {
		return nil, fmt.Errorf("failed to create Google GenAI client: %w", err)
	}

	return &GoogleGenAIClient{
		client: client,
		logger: logger,
	}, nil
}

// Done closes the client (no-op in new SDK)
func (c *GoogleGenAIClient) Done() {
	// The new google.golang.org/genai SDK handles connection management automatically
}

// Chat performs a non-streaming chat completion
func (c *GoogleGenAIClient) Chat(ctx context.Context, req *ChatRequest) (ChatResponse, error) {
	c.logger.V(1).Info("performing non-streaming chat", "model", req.Model)

	// Convert core messages to Gemini contents
	contents, systemInstruction := convertCoreMessagesToGeminiContents(req.Messages)

	genaiTools, err := convertCoreToolsToGenAITools(req.Tools)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("failed to convert tools: %w", err)
	}

	// Create generation config
	config := &genai.GenerateContentConfig{}

	// Set generation parameters
	if req.Temperature != nil {
		temp := float32(*req.Temperature)
		config.Temperature = &temp
	}
	if req.TopP != nil {
		topP := float32(*req.TopP)
		config.TopP = &topP
	}
	if req.MaxOutputTokens != nil {
		maxTokens := int32(*req.MaxOutputTokens)
		config.MaxOutputTokens = maxTokens
	}
	if systemInstruction != nil {
		config.SystemInstruction = systemInstruction
	}
	if thinking := thinkingConfigFromParams(req.Thinking, req.ThinkingBudget, req.ThinkingLevel); thinking != nil {
		config.ThinkingConfig = thinking
	}
	if len(genaiTools) > 0 {
		config.Tools = genaiTools
	}

	// Generate content
	result, err := c.client.Models.GenerateContent(ctx, req.Model, contents, config)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("failed to generate content: %w", err)
	}

	// Convert response to core message
	responseMsg := &core.Message{
		Role:    core.AssistantMessageRole,
		Content: result.Text(),
	}

	return ChatResponse{
		Message: *responseMsg,
		Model:   req.Model,
	}, nil
}

// ChatStream performs a streaming chat completion
func (c *GoogleGenAIClient) ChatStream(ctx context.Context, req *ChatRequest) (
	<-chan *core.Message,
	<-chan *core.Delta,
	<-chan *core.Part,
	<-chan error,
) {
	c.logger.V(1).Info("starting streaming chat", "model", req.Model)

	msgChan := make(chan *core.Message, 1)
	deltaChan := make(chan *core.Delta, 10)
	partChan := make(chan *core.Part, 10)
	errChan := make(chan error, 1)

	// Convert core messages to Gemini contents
	contents, systemInstruction := convertCoreMessagesToGeminiContents(req.Messages)

	genaiTools, err := convertCoreToolsToGenAITools(req.Tools)

	if err != nil {
		errChan <- fmt.Errorf("failed to convert tools: %w", err)
		close(msgChan)
		close(deltaChan)
		close(partChan)
		close(errChan)
		return msgChan, deltaChan, partChan, errChan
	}

	go func() {
		// Create generation config
		config := &genai.GenerateContentConfig{}

		// Set generation parameters
		if req.Temperature != nil {
			temp := float32(*req.Temperature)
			config.Temperature = &temp
		}
		if req.TopP != nil {
			topP := float32(*req.TopP)
			config.TopP = &topP
		} else {
			topP := float32(0.95)
			config.TopP = &topP
		}
		if req.MaxOutputTokens != nil {
			maxTokens := int32(*req.MaxOutputTokens)
			config.MaxOutputTokens = maxTokens
		}
		if systemInstruction != nil {
			config.SystemInstruction = systemInstruction
		}
		if thinking := thinkingConfigFromParams(req.Thinking, req.ThinkingBudget, req.ThinkingLevel); thinking != nil {
			config.ThinkingConfig = thinking
		}
		if len(genaiTools) > 0 {
			config.Tools = genaiTools
		}

		// log config
		c.logger.V(1).Info("gemini config:", "config", config)
		c.logger.V(1).Info("gemini contents:", "contents", contents)

		// Start streaming
		stream := c.client.Models.GenerateContentStream(ctx, req.Model, contents, config)

		defer close(msgChan)
		defer close(deltaChan)
		defer close(partChan)
		defer close(errChan)

		acc := NewGeminiStreamAcc()

		// The new SDK returns an iterator, not a channel
		for result, err := range stream {
			if err != nil {
				errChan <- fmt.Errorf("stream error: %w", err)
				return
			}

			// Add result to accumulator
			acc.Add(result)

			// Send text deltas
			if deltaText := acc.GetDelta(); deltaText != "" {
				delta := &core.Delta{
					Type:  "response.output_text.delta",
					Delta: deltaText,
				}
				select {
				case deltaChan <- delta:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			// Send thinking summary deltas
			if thoughtDelta := acc.GetThoughtDelta(); thoughtDelta != "" {
				delta := &core.Delta{
					Type:  "response.reasoning_summary_text.delta",
					Delta: thoughtDelta,
				}
				select {
				case deltaChan <- delta:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
				select {
				case partChan <- &core.Part{
					Type: "response.reasoning_summary_part.added",
					Text: thoughtDelta,
				}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			// Emit completed tool calls (if any) as separate messages
			if toolCalls := acc.GetAllToolCalls(); len(toolCalls) > 0 {
				select {
				case msgChan <- &core.Message{
					ToolCalls: toolCalls,
				}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			// Check for completed content
			if text, ok := acc.JustFinishedContent(); ok {
				select {
				case msgChan <- &core.Message{
					Role:    core.AssistantMessageRole,
					Content: text,
				}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			if summary, ok := acc.JustFinishedThoughtSummary(); ok {
				select {
				case partChan <- &core.Part{
					Type: "response.reasoning_summary_part.done",
					Text: summary,
				}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			// Send completion part when finished
			if acc.IsFinished() {
				select {
				case partChan <- &core.Part{Type: "response.completed"}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
				break
			}
		}
	}()

	return msgChan, deltaChan, partChan, errChan
}

// Vector performs vector embedding (placeholder implementation)
func (c *GoogleGenAIClient) Vector(ctx context.Context, content string) (*core.Embedding, error) {
	// Note: This is a placeholder. The new SDK has embedding support,
	// but it requires specifying an embedding model.
	return &core.Embedding{
		ID:      "placeholder",
		Vector:  []float32{},
		Content: content,
	}, fmt.Errorf("vector embeddings not implemented in new SDK migration")
}

func thinkingConfigFromParams(thinking *bool, thinkingBudget *int64, thinkingLevel *string) *genai.ThinkingConfig {
	cfg := &genai.ThinkingConfig{
		IncludeThoughts: true,
	}

	if thinkingLevel != nil && strings.TrimSpace(*thinkingLevel) != "" {
		switch strings.ToLower(strings.TrimSpace(*thinkingLevel)) {
		case "minimal":
			cfg.ThinkingLevel = genai.ThinkingLevelMinimal
		case "low":
			cfg.ThinkingLevel = genai.ThinkingLevelLow
		case "medium":
			cfg.ThinkingLevel = genai.ThinkingLevelMedium
		case "high":
			cfg.ThinkingLevel = genai.ThinkingLevelHigh
		default:
			// ignore invalid
		}
	}
	if thinkingBudget != nil {
		if thinking == nil || *thinking {
			val := int32(*thinkingBudget)
			cfg.ThinkingBudget = &val
		}
	}

	return cfg
}

func convertCoreToolsToGenAITools(tools []*core.Tool) ([]*genai.Tool, error) {
	if len(tools) == 0 {
		return nil, nil
	}

	functions := make([]*genai.FunctionDeclaration, 0, len(tools))
	for _, tool := range tools {
		if tool == nil || tool.Name == "" {
			continue
		}

		schema := map[string]any{}
		if len(tool.JSONSchema) > 0 {
			if err := json.Unmarshal(tool.JSONSchema, &schema); err != nil {
				return nil, fmt.Errorf("tool %q schema invalid: %w", tool.Name, err)
			}
		}
		if _, ok := schema["type"]; !ok {
			schema["type"] = "object"
		}
		if _, ok := schema["properties"]; !ok {
			schema["properties"] = map[string]any{}
		}
		if ap, ok := schema["additionalProperties"]; !ok || ap != false {
			schema["additionalProperties"] = false
		}

		functions = append(functions, &genai.FunctionDeclaration{
			Name:                 tool.Name,
			Description:          tool.Description,
			ParametersJsonSchema: schema,
		})
	}

	if len(functions) == 0 {
		return nil, nil
	}

	return []*genai.Tool{
		{
			FunctionDeclarations: functions,
		},
	}, nil
}
