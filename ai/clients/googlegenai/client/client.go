package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bttb/ai/core"

	"github.com/go-logr/logr"
	"google.golang.org/genai"
)

func friendlyGeminiError(err error) error {
	if err == nil {
		return nil
	}
	s := err.Error()
	sl := strings.ToLower(s)

	// Auth / permission
	if strings.Contains(s, "PERMISSION_DENIED") || strings.Contains(sl, "permission_denied") || strings.Contains(sl, "permission denied") || strings.Contains(sl, "403") {
		return fmt.Errorf("Access denied. Please check permissions and try again.")
	}
	if strings.Contains(sl, "api key") && (strings.Contains(sl, "invalid") || strings.Contains(sl, "not valid") || strings.Contains(sl, "missing")) {
		return fmt.Errorf("Authentication failed. Please check the API key configuration.")
	}

	// Quota / rate limit
	if strings.Contains(s, "RESOURCE_EXHAUSTED") || strings.Contains(sl, "resource_exhausted") || strings.Contains(sl, "quota") {
		return fmt.Errorf("We're being rate-limited right now. Please wait a moment and try again.")
	}
	if strings.Contains(sl, "429") || strings.Contains(sl, "rate limit") || strings.Contains(sl, "too many requests") {
		return fmt.Errorf("We’re being rate-limited right now. Please wait a moment and try again.")
	}

	// Server errors
	if strings.Contains(sl, "500") || strings.Contains(sl, "502") || strings.Contains(sl, "503") || strings.Contains(sl, "internal") || strings.Contains(sl, "overloaded") {
		return fmt.Errorf("The AI service is temporarily unavailable. Please try again in a moment.")
	}

	// Model not found
	if strings.Contains(sl, "not found") || strings.Contains(sl, "404") || strings.Contains(sl, "model not found") {
		return fmt.Errorf("The requested model was not found. Please check the model name in your settings.")
	}

	// Invalid argument / bad request
	if strings.Contains(s, "INVALID_ARGUMENT") || strings.Contains(sl, "invalid_argument") || strings.Contains(sl, "invalid argument") || strings.Contains(sl, "400") {
		return fmt.Errorf("The request settings were invalid. Please adjust your settings and try again.")
	}

	// Timeouts / cancellations
	if strings.Contains(sl, "deadline exceeded") || strings.Contains(sl, "context deadline exceeded") {
		return fmt.Errorf("The request timed out. Please try again.")
	}
	if strings.Contains(sl, "context canceled") || strings.Contains(sl, "context cancelled") {
		return fmt.Errorf("The request was cancelled. Please try again.")
	}

	return err
}

func validateGeminiParams(req *ChatRequest) error {
	if req == nil {
		return nil
	}
	if req.MaxOutputTokens != nil && *req.MaxOutputTokens <= 0 {
		return fmt.Errorf("max output tokens must be > 0 (got %d)", *req.MaxOutputTokens)
	}
	if req.ThinkingBudget != nil && *req.ThinkingBudget < 0 {
		return fmt.Errorf("thinking budget must be >= 0 (got %d)", *req.ThinkingBudget)
	}
	return nil
}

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
	if err := validateGeminiParams(req); err != nil {
		return ChatResponse{}, fmt.Errorf("Your settings are invalid: %v.", err)
	}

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
	if thinking := thinkingConfigFromParams(req.Model, req.Thinking, req.ThinkingBudget, req.ThinkingLevel); thinking != nil {
		config.ThinkingConfig = thinking
	}
	if len(genaiTools) > 0 {
		config.Tools = genaiTools
	}
	maybeEnableGoogleSearchTool(config, req.Model, req.WebSearch)

	// Generate content
	result, err := c.client.Models.GenerateContent(ctx, req.Model, contents, config)
	if err != nil {
		return ChatResponse{}, friendlyGeminiError(fmt.Errorf("failed to generate content: %w", err))
	}

	// Response-level safety/finish handling: the call succeeded but produced no usable text.
	if result != nil && strings.TrimSpace(result.Text()) == "" && len(result.Candidates) > 0 && result.Candidates[0] != nil {
		fr := strings.ToLower(strings.TrimSpace(string(result.Candidates[0].FinishReason)))
		switch fr {
		case "safety", "blocked", "block", "content_filter", "content_filtering":
			return ChatResponse{}, fmt.Errorf("I can’t help with that request. Try rephrasing or asking about a different topic.")
		case "recitation", "copyright":
			return ChatResponse{}, fmt.Errorf("I can’t complete that request because it may reproduce copyrighted content. Try asking for a summary instead.")
		}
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
		const streamTimeout = 5 * time.Minute
		streamCtx, streamCancel := context.WithTimeout(ctx, streamTimeout)
		defer streamCancel()

		if err := validateGeminiParams(req); err != nil {
			errChan <- fmt.Errorf("Your settings are invalid: %v.", err)
			close(msgChan)
			close(deltaChan)
			close(partChan)
			close(errChan)
			return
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
		if thinking := thinkingConfigFromParams(req.Model, req.Thinking, req.ThinkingBudget, req.ThinkingLevel); thinking != nil {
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
		stream := c.client.Models.GenerateContentStream(streamCtx, req.Model, contents, config)

		defer close(msgChan)
		defer close(deltaChan)
		defer close(partChan)
		defer close(errChan)

		acc := NewGeminiStreamAcc()
		var pendingOutputText strings.Builder
		sawToolCalls := false
		outputTextUnlocked := false
		outputTextUnlockAfter := 800 * time.Millisecond
		stepStart := time.Now()
		suppressOutputText := false

		for result, err := range stream {
			if err != nil {
				errChan <- friendlyGeminiError(fmt.Errorf("stream error: %w", err))
				return
			}

			acc.Add(result)

			// --- Thought block lifecycle (aligned with OpenAI reasoning_summary events) ---
			if acc.ThoughtBlockJustStarted() {
				if thoughtDelta := acc.GetThoughtDelta(); thoughtDelta != "" {
					select {
					case deltaChan <- &core.Delta{
						Type:  "response.reasoning_summary_text.delta",
						Delta: thoughtDelta,
					}:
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
			} else if thoughtDelta := acc.GetThoughtDelta(); thoughtDelta != "" {
				select {
				case deltaChan <- &core.Delta{
					Type:  "response.reasoning_summary_text.delta",
					Delta: thoughtDelta,
				}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			if summary, ok := acc.ThoughtBlockJustEnded(); ok {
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

			// --- Output text deltas ---
			if textDelta := acc.GetDelta(); textDelta != "" {
				if suppressOutputText || sawToolCalls {
					// Tool path: don't stream any output_text for this step.
				} else {
				// Short grace period: buffer output text to avoid showing
				// "pre-tool" drafts that are often repeated after tools run.
				// After the grace window passes with no tool calls, unlock
				// streaming and forward output deltas live.
				if !outputTextUnlocked && !sawToolCalls && time.Since(stepStart) >= outputTextUnlockAfter {
					outputTextUnlocked = true
					if pendingOutputText.Len() > 0 {
						select {
						case deltaChan <- &core.Delta{
							Type:  "response.output_text.delta",
							Delta: pendingOutputText.String(),
						}:
						case <-ctx.Done():
							errChan <- ctx.Err()
							return
						}
						pendingOutputText.Reset()
					}
				}

				if outputTextUnlocked {
					select {
					case deltaChan <- &core.Delta{
						Type:  "response.output_text.delta",
						Delta: textDelta,
					}:
					case <-ctx.Done():
						errChan <- ctx.Err()
						return
					}
				} else {
					pendingOutputText.WriteString(textDelta)
				}
				}
			}

			// --- Tool calls ---
			if toolCalls := acc.GetAllToolCalls(); len(toolCalls) > 0 {
				sawToolCalls = true
				suppressOutputText = true
				outputTextUnlocked = false
				pendingOutputText.Reset()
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

			// Finished content goes on msgChan for memory/agent loop.
			// response.completed is NOT emitted here; the route handler
			// sends the single terminal {"ok":true} after all channels close.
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

			if acc.IsFinished() {
				break
			}
		}

		// Flush buffered output text deltas only if this step did not use tools.
		if !sawToolCalls && pendingOutputText.Len() > 0 && !outputTextUnlocked {
			select {
			case deltaChan <- &core.Delta{
				Type:  "response.output_text.delta",
				Delta: pendingOutputText.String(),
			}:
			case <-ctx.Done():
				errChan <- ctx.Err()
				return
			}
		}

		// Response-level terminal error (e.g., safety block): surface as error so UI can stop.
		if termErr := acc.TerminalError(); termErr != "" {
			errChan <- fmt.Errorf("%s", termErr)
			return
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

func isGemini3Model(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(m, "gemini-3") || strings.Contains(m, "gemini-3")
}

func thinkingConfigFromParams(model string, thinking *bool, thinkingBudget *int64, thinkingLevel *string) *genai.ThinkingConfig {
	explicitlyEnabled := thinking != nil && *thinking
	hasLevel := thinkingLevel != nil && strings.TrimSpace(*thinkingLevel) != ""
	hasBudget := thinkingBudget != nil
	gemini3 := isGemini3Model(model)

	// Gemini 3 models always think; ensure we stream thoughts and set level.
	if gemini3 {
		cfg := &genai.ThinkingConfig{IncludeThoughts: true}
		if hasLevel {
			cfg.ThinkingLevel = parseThinkingLevel(*thinkingLevel)
		} else {
			cfg.ThinkingLevel = genai.ThinkingLevelHigh
		}
		return cfg
	}

	// Gemini 2.5 and earlier: only enable thinking when explicitly requested.
	if !explicitlyEnabled && !hasLevel && !hasBudget {
		return nil
	}
	if thinking != nil && !*thinking {
		return nil
	}

	cfg := &genai.ThinkingConfig{IncludeThoughts: true}

	// Gemini 2.5 uses ThinkingBudget (not ThinkingLevel).
	// When no budget is specified, leave nil so the API uses its default
	// (dynamic thinking: the model adjusts budget per request complexity).
	if hasBudget {
		val := int32(*thinkingBudget)
		cfg.ThinkingBudget = &val
	}

	return cfg
}

func parseThinkingLevel(level string) genai.ThinkingLevel {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "minimal":
		return genai.ThinkingLevelMinimal
	case "low":
		return genai.ThinkingLevelLow
	case "medium":
		return genai.ThinkingLevelMedium
	case "high":
		return genai.ThinkingLevelHigh
	default:
		return genai.ThinkingLevelHigh
	}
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
