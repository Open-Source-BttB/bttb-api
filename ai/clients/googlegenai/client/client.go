package client

import (
	"context"
	"fmt"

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
	contents := convertCoreMessagesToGeminiContents(req.Messages)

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

	// Note: Thinking/reasoning configuration not available in current SDK version
	// TODO: Implement when thinking capabilities are added to the SDK

	// TODO: Implement tool/function calling support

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

	go func() {
		defer close(msgChan)
		defer close(deltaChan)
		defer close(partChan)
		defer close(errChan)

		// Convert core messages to Gemini contents
		contents := convertCoreMessagesToGeminiContents(req.Messages)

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

		// Note: Thinking/reasoning configuration not available in current SDK version

		// TODO: Implement tool/function calling support

		// Start streaming
		stream := c.client.Models.GenerateContentStream(ctx, req.Model, contents, config)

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
			if currentText := acc.GetCurrentText(); currentText != "" {
				select {
				case deltaChan <- &core.Delta{
					Type:  "text",
					Delta: currentText,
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
					Role:      core.AssistantMessageRole,
					Content:   text,
					ToolCalls: acc.GetAllToolCalls(),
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
