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

	var toolsForFunctionCalling []*core.Tool
	if req.WebSearch == nil || !*req.WebSearch {
		toolsForFunctionCalling = req.Tools
	} else {
		c.logger.V(1).Info("web_search enabled for Gemini; skipping function-calling tools")
	}

	genaiTools, err := convertCoreToolsToGenAITools(toolsForFunctionCalling)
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
	maybeEnableGoogleSearchTool(config, req.Model, req.WebSearch)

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
	if props := geminiProviderPropertiesFromResponse(result); len(props) > 0 {
		responseMsg.Metadata = &core.Metadata{
			ProviderProperties: props,
		}
		logProviderProperties(c.logger, "gemini non-stream web search/grounding output", props)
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

	var toolsForFunctionCalling []*core.Tool
	if req.WebSearch == nil || !*req.WebSearch {
		toolsForFunctionCalling = req.Tools
	} else {
		c.logger.V(1).Info("web_search enabled for Gemini stream; skipping function-calling tools")
	}

	genaiTools, err := convertCoreToolsToGenAITools(toolsForFunctionCalling)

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
		maybeEnableGoogleSearchTool(config, req.Model, req.WebSearch)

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
			if props, ok := acc.JustFinishedProviderProperties(); ok {
				logProviderProperties(c.logger, "gemini stream web search/grounding output", props)
				select {
				case msgChan <- &core.Message{
					Metadata: &core.Metadata{
						ProviderProperties: props,
					},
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

func maybeEnableGoogleSearchTool(config *genai.GenerateContentConfig, model string, webSearch *bool) {
	if config == nil || webSearch == nil || !*webSearch {
		return
	}
	if config.Tools == nil {
		config.Tools = make([]*genai.Tool, 0, 1)
	}
	useGoogleSearch := strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "gemini-3")
	for _, t := range config.Tools {
		if t == nil {
			continue
		}
		if useGoogleSearch && t.GoogleSearch != nil {
			return
		}
		if !useGoogleSearch && t.GoogleSearchRetrieval != nil {
			return
		}
	}

	if useGoogleSearch {
		config.Tools = append(config.Tools, &genai.Tool{
			GoogleSearch: &genai.GoogleSearch{},
		})
		return
	}

	// if useGoogleSearch {
	// 	// Use dynamic retrieval config for grounding (mode MODE_DYNAMIC, threshold 0.3).
	// 	threshold := float32(0.3)
	// 	config.Tools = append(config.Tools, &genai.Tool{
	// 		GoogleSearchRetrieval: &genai.GoogleSearchRetrieval{
	// 			DynamicRetrievalConfig: &genai.DynamicRetrievalConfig{
	// 				DynamicThreshold: &threshold,
	// 				Mode:             genai.DynamicRetrievalConfigModeDynamic,
	// 			},
	// 		},
	// 	})
	// 	return
	// }

}

func geminiProviderPropertiesFromResponse(result *genai.GenerateContentResponse) map[string]any {
	if result == nil || len(result.Candidates) == 0 || result.Candidates[0] == nil {
		return nil
	}
	candidate := result.Candidates[0]
	props := map[string]any{}
	if m := toJSONObject(candidate.GroundingMetadata); m != nil {
		props["grounding_metadata"] = m
	}
	if m := toJSONObject(candidate.CitationMetadata); m != nil {
		props["citation_metadata"] = m
	}
	if m := toJSONObject(candidate.URLContextMetadata); m != nil {
		props["url_context_metadata"] = m
	}
	if len(props) == 0 {
		return nil
	}
	return props
}

func logProviderProperties(logger *logr.Logger, label string, props map[string]any) {
	if logger == nil || len(props) == 0 {
		return
	}
	logGroundingQueriesAndSupport(logger, props)
	b, err := json.MarshalIndent(props, "", "  ")
	if err != nil {
		logger.Info("web search/grounding output (marshal failed)", "label", label, "error", err)
		return
	}
	logger.V(1).Info(label, "payload", string(b))
}

// logGroundingQueriesAndSupport logs webSearchQueries and the reasoning (grounding chunks + supports) from grounding metadata.
func logGroundingQueriesAndSupport(logger *logr.Logger, props map[string]any) {
	if logger == nil {
		return
	}
	g, _ := props["grounding_metadata"].(map[string]any)
	if g == nil {
		return
	}

	// Web search queries
	if qs, ok := g["webSearchQueries"].([]any); ok && len(qs) > 0 {
		queries := make([]string, 0, len(qs))
		for _, q := range qs {
			if s, ok := q.(string); ok {
				queries = append(queries, s)
			}
		}
		if len(queries) > 0 {
			logger.Info("grounding: web search queries", "queries", queries)
		}
	}

	// Grounding chunks (sources returned)
	if chunks, ok := g["groundingChunks"].([]any); ok && len(chunks) > 0 {
		for i, c := range chunks {
			cm, _ := c.(map[string]any)
			if cm == nil {
				continue
			}
			web, _ := cm["web"].(map[string]any)
			if web != nil {
				uri, _ := web["uri"].(string)
				title, _ := web["title"].(string)
				logger.Info("grounding: source chunk", "index", i, "title", title, "uri", uri)
			}
		}
	}

	// Grounding supports: which segment of the answer is supported by which chunk indices
	if supports, ok := g["groundingSupports"].([]any); ok && len(supports) > 0 {
		for i, s := range supports {
			sm, _ := s.(map[string]any)
			if sm == nil {
				continue
			}
			segmentText := ""
			if seg, _ := sm["segment"].(map[string]any); seg != nil {
				segmentText, _ = seg["text"].(string)
			}
			indices, _ := sm["groundingChunkIndices"].([]any)
			idxStrs := make([]int, 0, len(indices))
			for _, ii := range indices {
				switch v := ii.(type) {
				case float64:
					idxStrs = append(idxStrs, int(v))
				case int:
					idxStrs = append(idxStrs, v)
				}
			}
			logger.Info("grounding: reasoning (segment supported by chunks)", "support_index", i, "segment_text", segmentText, "grounding_chunk_indices", idxStrs)
		}
	}
}
