package client

import (
	"bttb/ai/core"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
	// "github.com/openai/openai-go"
	// "github.com/openai/openai-go/option"
)

type OpenAIClient struct {
	opts []option.RequestOption

	client *openai.Client

	model string

	logger *logr.Logger
}

const minMaxOutputTokens = 16

func friendlyOpenAIRequestError(err error) error {
	if err == nil {
		return nil
	}
	s := err.Error()
	sl := strings.ToLower(s)

	if strings.Contains(s, "Invalid 'max_output_tokens'") && strings.Contains(s, "Expected a value >=") {
		return fmt.Errorf("Your settings are invalid: max output tokens must be at least %d. Please increase it and try again.", minMaxOutputTokens)
	}
	if strings.Contains(s, "invalid_request_error") {
		return fmt.Errorf("The request settings were invalid. Please adjust your settings and try again.")
	}
	if strings.Contains(s, "401") || strings.Contains(sl, "invalid api key") || strings.Contains(sl, "incorrect api key") {
		return fmt.Errorf("Authentication failed. Please check the API key configuration.")
	}
	if strings.Contains(s, "403") || strings.Contains(sl, "permission denied") {
		return fmt.Errorf("Access denied. Please check permissions and try again.")
	}
	if strings.Contains(s, "404") || strings.Contains(sl, "model not found") || strings.Contains(sl, "does not exist") {
		return fmt.Errorf("The requested model was not found. Please check the model name in your settings.")
	}
	if strings.Contains(s, "429") || strings.Contains(sl, "rate limit") || strings.Contains(sl, "too many requests") {
		return fmt.Errorf("We're being rate-limited right now. Please wait a moment and try again.")
	}
	if strings.Contains(s, "500") || strings.Contains(s, "502") || strings.Contains(s, "503") || strings.Contains(sl, "server error") || strings.Contains(sl, "overloaded") {
		return fmt.Errorf("The AI service is temporarily unavailable. Please try again in a moment.")
	}
	if strings.Contains(sl, "deadline exceeded") || strings.Contains(sl, "context deadline exceeded") {
		return fmt.Errorf("The request timed out. Please try again.")
	}
	if strings.Contains(sl, "context canceled") || strings.Contains(sl, "context cancelled") {
		return fmt.Errorf("The request was cancelled. Please try again.")
	}
	return err
}

func normalizeMaxOutputTokens(v *int64) (out *int64, userErr error) {
	if v == nil {
		return nil, nil
	}
	if *v < minMaxOutputTokens {
		return nil, fmt.Errorf("max output tokens must be at least %d (got %d)", minMaxOutputTokens, *v)
	}
	return v, nil
}

// ClientOption is a function that modifies the client
type ClientOption option.RequestOption

func NewClient(logger *logr.Logger, options ...ClientOption) *OpenAIClient {
	o := &OpenAIClient{}

	for _, option := range options {
		o.opts = append(o.opts, option)
	}

	client := openai.NewClient(o.opts...)

	return &OpenAIClient{
		client: &client,
		model:  "gpt-4o",
		logger: logger,
	}
}

// WithBaseURL sets the base URL for the client
func WithBaseURL(url string) ClientOption {
	return option.WithBaseURL(url)
}

// WithAPIKey
func WithAPIKey(key string) ClientOption {
	return option.WithAPIKey(key)
}

// WithHTTPClient
func WithHTTPClient(client *http.Client) ClientOption {
	return option.WithHTTPClient(client)
}

// Convert your Tool to OpenAI's ChatCompletionToolUnionParam
func ToOpenAIToolParam(t *core.Tool) (*openai.ChatCompletionToolUnionParam, error) {
	var schemaMap map[string]interface{}
	if err := json.Unmarshal(t.JSONSchema, &schemaMap); err != nil {
		return nil, err
	}

	fd := openai.FunctionDefinitionParam{
		Name:        t.Name,
		Description: openai.String(t.Description),
		Parameters:  openai.FunctionParameters(schemaMap),
	}

	tool := openai.ChatCompletionFunctionTool(fd)

	return &tool, nil
}

// Convert your Tool to Responses API ToolUnionParam
func ToResponsesToolParam(t *core.Tool) (*responses.ToolUnionParam, error) {
	var schemaMap map[string]any
	if err := json.Unmarshal(t.JSONSchema, &schemaMap); err != nil {
		return nil, err
	}

	// Ensure schema meets Responses API requirements
	if _, ok := schemaMap["type"]; !ok {
		schemaMap["type"] = "object"
	}
	if _, ok := schemaMap["properties"]; !ok {
		schemaMap["properties"] = map[string]any{}
	}
	// additionalProperties must be explicitly provided and be false
	if ap, ok := schemaMap["additionalProperties"]; !ok || ap != false {
		schemaMap["additionalProperties"] = false
	}

	ft := responses.FunctionToolParam{
		Strict:     param.NewOpt(true),
		Parameters: schemaMap,
		Name:       t.Name,
	}
	if t.Description != "" {
		ft.Description = param.NewOpt(t.Description)
	}

	tool := responses.ToolUnionParam{OfFunction: &ft}
	return &tool, nil
}

// Response calls the OpenAI Responses API (non-streaming) and returns a single assistant message
func (c *OpenAIClient) Response(ctx context.Context, req *ResponseRequest) (ResponseResponse, error) {
	c.logger.V(1).Info("received response message request")

	// Build Responses input
	openaiInput := responses.ResponseNewParamsInputUnion{
		OfInputItemList: []responses.ResponseInputItemUnionParam{},
	}

	for _, message := range req.Messages {
		responseItem := convertMessageToOpenAIResponseInputItem(message)
		c.logger.V(1).Info("responseItem", "responseItem", responseItem)
		openaiInput.OfInputItemList = append(openaiInput.OfInputItemList, responseItem...)
	}

	// Tools
	tools := []responses.ToolUnionParam{}
	for _, tool := range req.Tools {
		tr, err := ToResponsesToolParam(tool)
		if err != nil {
			return ResponseResponse{}, fmt.Errorf("error converting responses tool: %w", err)
		}
		tools = append(tools, *tr)
	}
	tools = maybeEnableOpenAIWebSearchTool(tools, req.WebSearch)

	// Create a new response (non-streaming)
	res, err := c.client.Responses.New(ctx, responses.ResponseNewParams{
		Input: openaiInput,
		Model: openai.ChatModel(req.Model),
		Tools: tools,
		Store: param.NewOpt(false),
		// Reasoning: responses.ReasoningParam{
		// 	Effort:  shared.ReasoningEffortMinimal,
		// 	Summary: shared.ReasoningSummaryDetailed,
		// },
	})
	if err != nil {
		return ResponseResponse{}, friendlyOpenAIRequestError(err)
	}

	// Check response-level status before extracting content.
	switch res.Status {
	case responses.ResponseStatusFailed:
		return ResponseResponse{}, fmt.Errorf("Something went wrong while generating the response. Please try again.")
	case responses.ResponseStatusIncomplete:
		return ResponseResponse{}, fmt.Errorf("The response was cut off before it could finish. Try increasing the max output tokens.")
	case responses.ResponseStatusCancelled:
		return ResponseResponse{}, fmt.Errorf("The request was cancelled. Please try again.")
	}

	// Extract assistant text content from non-streaming output
	content := ""
	hasRefusal := false
	for _, item := range res.Output {
		switch v := item.AsAny().(type) {
		case responses.ResponseOutputMessage:
			for _, cpart := range v.Content {
				if cpart.Type == "output_text" && cpart.Text != "" {
					content += cpart.Text
				}
				if cpart.Refusal != "" {
					hasRefusal = true
				}
			}
		}
	}

	if hasRefusal && content == "" {
		return ResponseResponse{}, fmt.Errorf("I can't help with that request. Try rephrasing or asking about a different topic.")
	}
	if content == "" && res.Status == responses.ResponseStatusCompleted {
		return ResponseResponse{}, fmt.Errorf("The model finished without producing a response. Please try again.")
	}

	return ResponseResponse{
		Message: core.Message{Role: core.AssistantMessageRole, Content: content},
		Model:   res.Model,
	}, nil
}

// ResponseStreamAcc streams responses using the Responses API and emits structured events
// via channels, powered by the accumulator defined in response_stream_acc.go. This is a
// higher-level, optimized variant of ResponseStream that uses the accumulator to robustly
// handle text, function tool calls, reasoning, web_search, image_generation and file_search.
func (c *OpenAIClient) ResponseStream(ctx context.Context, req *ChatRequest) (
	<-chan *core.Message,
	<-chan *core.Delta,
	<-chan *core.Part,
	<-chan error,
) {
	c.logger.V(1).Info("received response stream (accumulator) message request")

	msgChan := make(chan *core.Message)
	deltaChan := make(chan *core.Delta)
	partChan := make(chan *core.Part)
	errChan := make(chan error, 1)

	openaiInput := responses.ResponseNewParamsInputUnion{
		OfInputItemList: []responses.ResponseInputItemUnionParam{},
	}

	for _, message := range req.Messages {
		responseItem := convertMessageToOpenAIResponseInputItem(message)
		c.logger.V(1).Info("responseItem", "responseItem", responseItem)
		openaiInput.OfInputItemList = append(openaiInput.OfInputItemList, responseItem...)
	}

	// Tools
	tools := []responses.ToolUnionParam{}
	for _, tool := range req.Tools {
		tr, err := ToResponsesToolParam(tool)
		if err != nil {
			errChan <- fmt.Errorf("error converting responses tool: %w", err)
			close(msgChan)
			close(deltaChan)
			close(partChan)
			close(errChan)
			return msgChan, deltaChan, partChan, errChan
		}
		tools = append(tools, *tr)
	}
	tools = maybeEnableOpenAIWebSearchTool(tools, req.WebSearch)
	c.logger.V(1).Info("kicking async go func for response stream", "input", openaiInput, "model", req.Model, "tools", tools)

	go func() {
		// Pass through additional params as defined in ChatRequest (see types.go lines 11-16)
		newParams := responses.ResponseNewParams{
			Input: openaiInput,
			Model: openai.ChatModel(req.Model),
			Tools: tools,
			Store: param.NewOpt(false),
		}

		// Set optional parameters if present in the request
		if req.Temperature != nil {
			newParams.Temperature = param.NewOpt(*req.Temperature)
		}
		// ReasoningEffort
		// Reasoning: responses.ReasoningParam{
		// 	Effort:  shared.ReasoningEffortMinimal,
		// 	Summary: shared.ReasoningSummaryDetailed,
		// },

		if req.ReasoningEffort != nil {
			newParams.Reasoning = responses.ReasoningParam{
				Effort:  shared.ReasoningEffort(*req.ReasoningEffort),
				Summary: shared.ReasoningSummary(shared.ReasoningGenerateSummaryAuto),
			}
		}
		// MaxOutputTokens
		if req.MaxOutputTokens != nil {
			if normalized, userErr := normalizeMaxOutputTokens(req.MaxOutputTokens); userErr != nil {
				errChan <- fmt.Errorf("Your settings are invalid: %v.", userErr)
				return
			} else if normalized != nil {
				newParams.MaxOutputTokens = param.NewOpt(int64(*normalized))
			}
		}
		// TopP
		if req.TopP != nil {
			newParams.TopP = param.NewOpt(*req.TopP)
		}

		stream := c.client.Responses.NewStreaming(ctx, newParams)

		defer close(msgChan)
		defer close(deltaChan)
		defer close(partChan)
		defer close(errChan)
		defer stream.Close()

		acc := NewResponseStreamAcc()
		var pendingOutputText strings.Builder
		sawToolCalls := false
		outputTextUnlocked := false
		outputTextUnlockAfter := 800 * time.Millisecond
		stepStart := time.Now()
		suppressOutputText := false

		for stream.Next() {
			data := stream.Current()

			c.logger.V(1).Info("openai stream event", "type", data.Type)

			// forward typed deltas if present
			if data.Delta != "" {
				// Buffer output_text deltas until we know whether this model step
				// will invoke tools. Tool-using steps are typically followed by
				// another model call, which can make early streamed text feel
				// duplicated/repetitive in the UI.
				if data.Type == "response.output_text.delta" {
					if suppressOutputText || sawToolCalls {
						// Tool path: don't stream any output_text for this step.
						continue
					}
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
							Delta: data.Delta,
						}:
						case <-ctx.Done():
							errChan <- ctx.Err()
							return
						}
					} else {
						pendingOutputText.WriteString(data.Delta)
					}
				} else {
					delta := &core.Delta{
						Type:  data.Type,
						Delta: data.Delta,
					}
					select {
					case deltaChan <- delta:
					case <-ctx.Done():
						errChan <- ctx.Err()
						return
					}
				}
			}

			// add event to accumulator
			acc.Add(data)

			// Detect tool call start ASAP (before JustFinishedToolCall()) so we can
			// avoid flushing any "pre-tool" text that might later be repeated.
			for {
				_, itemType, _, ok := acc.JustOutputItemAdded()
				if !ok {
					break
				}
				if itemType == "function_call" {
					sawToolCalls = true
					suppressOutputText = true
					outputTextUnlocked = false
					pendingOutputText.Reset()
				}
			}

			// // Surface terminal/structural signals directly so downstream can render reliably
			// if data.Type == "response.output_item.done" {
			// 	select {
			// 	case partChan <- &core.Part{Type: "response.output_item.done"}:
			// 	case <-ctx.Done():
			// 		errChan <- ctx.Err()
			// 		return
			// 	}
			// }

			// response.completed is NOT forwarded here; the route handler
			// sends the single terminal {"ok":true} after all channels close.

			// Emit content part events (added/done)
			for {
				if text, refusal, ok := acc.JustContentPartAdded(); ok {
					part := &core.Part{
						Type:    "response.content_part.added",
						Text:    text,
						Refusal: refusal,
					}
					select {
					case partChan <- part:
					case <-ctx.Done():
						errChan <- ctx.Err()
						return
					}
					continue
				}
				break
			}
			for {
				text, refusal, ok := acc.JustContentPartDone()
				if !ok {
					break
				}
				part := &core.Part{
					Type:    "response.content_part.done",
					Text:    text,
					Refusal: refusal,
				}
				select {
				case partChan <- part:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			// Emit reasoning summary part events (added/done)
			for {
				if text, ok := acc.JustReasoningSummaryPartAdded(); ok {
					part := &core.Part{
						Type: "response.reasoning_summary_part.added",
						Text: text,
					}
					select {
					case partChan <- part:
					case <-ctx.Done():
						errChan <- ctx.Err()
						return
					}
					continue
				}
				break
			}
			for {
				if text, ok := acc.JustReasoningSummaryPartDone(); ok {
					part := &core.Part{
						Type: "response.reasoning_summary_part.done",
						Text: text,
					}
					select {
					case partChan <- part:
					case <-ctx.Done():
						errChan <- ctx.Err()
						return
					}
					continue
				}
				break
			}

			// Emit finished content
			if text, ok := acc.JustFinishedContent(); ok && text != "" {
				select {
				case msgChan <- &core.Message{Content: text}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

			// Emit finished function tool calls
			if callID, name, args, ok := acc.JustFinishedToolCall(); ok {
				sawToolCalls = true
				suppressOutputText = true
				outputTextUnlocked = false
				pendingOutputText.Reset()
				msgChan <- &core.Message{ToolCalls: []*core.ToolCall{{
					CallID:    callID,
					Name:      name,
					Arguments: json.RawMessage(args),
				}}}
			}

			// Emit finished reasoning summary
			// if stext, ok := acc.JustFinishedReasoningSummary(); ok && stext != "" {
			// 	msgChan <- &core.Message{
			// 		Reasoning: &core.Reasoning{
			// 			Summary: []string{stext},
			// 			// You may add additional fields as necessary
			// 		},
			// 	}
			// }

			// Emit finished web search
			if ws, ok := acc.JustFinishedWebSearch(); ok && ws != nil {
				// Minimal mapping to core.Message metadata
				msgChan <- &core.Message{Metadata: &core.Metadata{ProviderProperties: map[string]any{"web_search_id": ws.ID}}}
			}

			// Emit finished image generation
			if ig, ok := acc.JustFinishedImageGeneration(); ok && ig != nil {
				msgChan <- &core.Message{Metadata: &core.Metadata{ProviderProperties: map[string]any{"image_generation_id": ig.ID}}}
			}

			// Emit finished file search
			if fs, ok := acc.JustFinishedFileSearch(); ok && fs != nil {
				msgChan <- &core.Message{Metadata: &core.Metadata{ProviderProperties: map[string]any{"file_search_id": fs.ID}}}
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

		if stream.Err() != nil {
			c.logger.V(0).Info("openai stream error", "error", stream.Err())
			errChan <- friendlyOpenAIRequestError(stream.Err())
		}

		// Flush any text accumulated but never marked done (e.g. stream cut short).
		if remaining := acc.FlushRemainingContent(); remaining != "" {
			c.logger.V(1).Info("openai stream: flushing remaining content", "len", len(remaining))
			select {
			case msgChan <- &core.Message{Content: remaining}:
			case <-ctx.Done():
			}
		}

		// If the response ended with a terminal failure status (incomplete,
		// failed), surface it as an error so the UI can stop its spinner and
		// show a message to the user.
		if termErr := acc.TerminalError(); termErr != "" {
			c.logger.V(0).Info("openai stream terminated abnormally", "error", termErr)
			errChan <- fmt.Errorf("%s", termErr)
		}
	}()

	return msgChan, deltaChan, partChan, errChan
}

func maybeEnableOpenAIWebSearchTool(tools []responses.ToolUnionParam, webSearch *bool) []responses.ToolUnionParam {
	if webSearch == nil || !*webSearch {
		return tools
	}
	for _, t := range tools {
		if t.OfWebSearch != nil || t.OfWebSearchPreview != nil {
			return tools
		}
	}
	return append(tools, responses.ToolParamOfWebSearch(responses.WebSearchToolTypeWebSearch))
}

// func (c *OpenAIClient) Chat(ctx context.Context, req *ChatRequest) (ChatResponse, error) {
// 	openaiMessages := []openai.ChatCompletionMessageParamUnion{}

// 	for i, message := range req.Messages {
// 		openaiMessage := convertMessageToOpenAIMessage(message)
// 		fmt.Printf("message %d - %v\n", i, openaiMessage)
// 		openaiMessages = append(openaiMessages, openaiMessage)
// 	}

// 	openaiTools := []openai.ChatCompletionToolUnionParam{}

// 	for _, tool := range req.Tools {
// 		t, _ := ToOpenAIToolParam(tool)

// 		openaiTools = append(openaiTools, *t)
// 	}

// 	chatParams := openai.ChatCompletionNewParams{
// 		Messages: openaiMessages,
// 		Model:    c.model,
// 	}

// 	if len(openaiTools) != 0 {
// 		chatParams.Tools = openaiTools
// 	}

// 	res, err := c.client.Chat.Completions.New(ctx, chatParams)
// 	if err != nil {
// 		panic(err)
// 	}

// 	fmt.Printf("res: %v\n", res.Choices[0].Message.Role)

// 	m := OpenAIChatCompletionMessageToAgentAPIMessage(&res.Choices[0].Message)

// 	return ChatResponse{
// 		Message: m,
// 		Model:   res.Model,
// 	}, nil
// }

// func (c *OpenAIClient) ChatStream(ctx context.Context, req *ChatRequest) (<-chan *core.Message, <-chan string, <-chan error) {
// 	c.logger.V(1).Info("received chat stream message request")

// 	msgChan := make(chan *core.Message)
// 	deltaChan := make(chan string)
// 	errChan := make(chan error, 1)

// 	openaiMessages := []openai.ChatCompletionMessageParamUnion{}
// 	for _, message := range req.Messages {
// 		openaiMessages = append(openaiMessages, convertMessageToOpenAIMessage(message))
// 	}

// 	c.logger.V(1).Info("creating openai tools")
// 	openaiTools := []openai.ChatCompletionToolUnionParam{}
// 	for _, tool := range req.Tools {
// 		t, err := ToOpenAIToolParam(tool)
// 		if err != nil {
// 			errChan <- fmt.Errorf("error converting tool: %w", err)
// 			close(msgChan)
// 			close(deltaChan)
// 			close(errChan)
// 			return msgChan, deltaChan, errChan
// 		}
// 		openaiTools = append(openaiTools, *t)
// 	}

// 	chatParams := openai.ChatCompletionNewParams{
// 		Messages: openaiMessages,
// 		Model:    req.Model,
// 	}

// 	if len(openaiTools) > 0 {
// 		chatParams.Tools = openaiTools
// 	}

// 	c.logger.V(1).Info("kicking async go func for chat stream", "chatParams", chatParams)

// 	go func() {
// 		stream := c.client.Chat.Completions.NewStreaming(ctx, chatParams)

// 		defer close(msgChan)
// 		defer close(deltaChan)
// 		defer close(errChan)
// 		defer stream.Close()

// 		// Create accumulator for building the final message
// 		// The ChatCompletionAccumulator is used to assemble the full response from OpenAI's streamed chunks.
// 		// As tokens stream in, each chunk provides a piece of the final output, which may include message content,
// 		// tool calls, and other control information. The accumulator collects these token chunks,
// 		// updating its internal state until a full message, tool call, or refusal is completed.
// 		// You can then query the accumulator to determine if any portion of the response has just finished,
// 		// via JustFinishedContent(), JustFinishedToolCall(), or JustFinishedRefusal() methods.
// 		// This pattern enables efficient granular event handling and incremental rendering as the stream proceeds.
// 		acc := openai.ChatCompletionAccumulator{}

// 		// holds the message to be processed and sent down through the Go chan
// 		//currentMessage := &ChatResponse{}

// 		// iterate SSE from OpenAI stream
// 		for stream.Next() {
// 			chunk := stream.Current()
// 			acc.AddChunk(chunk)

// 			delta := ""

// 			if content, ok := acc.JustFinishedContent(); ok {
// 				// send the final message.
// 				// Blocks on reader grabbing message off channel
// 				msgChan <- &core.Message{
// 					Content: content,
// 				}
// 			}

// 			// if using tool calls
// 			if tool, ok := acc.JustFinishedToolCall(); ok {
// 				// send message with tool call to msg chan.
// 				// blocks on message being consumed by consumer.
// 				msgChan <- &core.Message{
// 					ToolCalls: []*core.ToolCall{
// 						{
// 							ID:        "woof_stream_tool",
// 							Name:      tool.Name,
// 							Arguments: json.RawMessage(tool.Arguments),
// 						},
// 					},
// 				}
// 			}

// 			if refusal, ok := acc.JustFinishedRefusal(); ok {
// 				c.logger.V(0).Error(fmt.Errorf("open ai refusal hit"), "unhandled refusal stream finished", "refusal", refusal)
// 			}

// 			if len(chunk.Choices) > 0 {
// 				delta = chunk.Choices[0].Delta.Content
// 			}

// 			select {
// 			case deltaChan <- delta:
// 			case <-ctx.Done():
// 				errChan <- ctx.Err()
// 				return
// 			}
// 		}

// 		if err := stream.Err(); err != nil {
// 			errChan <- fmt.Errorf("stream error: %w", err)
// 		}
// 	}()

// 	return msgChan, deltaChan, errChan
// }
