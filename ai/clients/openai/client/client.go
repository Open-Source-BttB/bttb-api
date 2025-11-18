package client

import (
	"bttb/ai/core"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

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

func (c *OpenAIClient) Chat(ctx context.Context, req *ChatRequest) (ChatResponse, error) {
	openaiMessages := []openai.ChatCompletionMessageParamUnion{}

	for i, message := range req.Messages {
		openaiMessage := convertMessageToOpenAIMessage(message)
		fmt.Printf("message %d - %v\n", i, openaiMessage)
		openaiMessages = append(openaiMessages, openaiMessage)
	}

	openaiTools := []openai.ChatCompletionToolUnionParam{}

	for _, tool := range req.Tools {
		t, _ := ToOpenAIToolParam(tool)

		openaiTools = append(openaiTools, *t)
	}

	chatParams := openai.ChatCompletionNewParams{
		Messages: openaiMessages,
		Model:    c.model,
	}

	if len(openaiTools) != 0 {
		chatParams.Tools = openaiTools
	}

	res, err := c.client.Chat.Completions.New(ctx, chatParams)
	if err != nil {
		panic(err)
	}

	fmt.Printf("res: %v\n", res.Choices[0].Message.Role)

	m := OpenAIChatCompletionMessageToAgentAPIMessage(&res.Choices[0].Message)

	return ChatResponse{
		Message: m,
		Model:   res.Model,
	}, nil
}

func (c *OpenAIClient) ChatStream(ctx context.Context, req *ChatRequest) (<-chan *core.Message, <-chan string, <-chan error) {
	c.logger.V(1).Info("received chat stream message request")

	msgChan := make(chan *core.Message)
	deltaChan := make(chan string)
	errChan := make(chan error, 1)

	openaiMessages := []openai.ChatCompletionMessageParamUnion{}
	for _, message := range req.Messages {
		openaiMessages = append(openaiMessages, convertMessageToOpenAIMessage(message))
	}

	c.logger.V(1).Info("creating openai tools")
	openaiTools := []openai.ChatCompletionToolUnionParam{}
	for _, tool := range req.Tools {
		t, err := ToOpenAIToolParam(tool)
		if err != nil {
			errChan <- fmt.Errorf("error converting tool: %w", err)
			close(msgChan)
			close(deltaChan)
			close(errChan)
			return msgChan, deltaChan, errChan
		}
		openaiTools = append(openaiTools, *t)
	}

	chatParams := openai.ChatCompletionNewParams{
		Messages: openaiMessages,
		Model:    req.Model,
	}

	if len(openaiTools) > 0 {
		chatParams.Tools = openaiTools
	}

	c.logger.V(1).Info("kicking async go func for chat stream", "chatParams", chatParams)

	go func() {
		stream := c.client.Chat.Completions.NewStreaming(ctx, chatParams)

		defer close(msgChan)
		defer close(deltaChan)
		defer close(errChan)
		defer stream.Close()

		// Create accumulator for building the final message
		// The ChatCompletionAccumulator is used to assemble the full response from OpenAI's streamed chunks.
		// As tokens stream in, each chunk provides a piece of the final output, which may include message content,
		// tool calls, and other control information. The accumulator collects these token chunks,
		// updating its internal state until a full message, tool call, or refusal is completed.
		// You can then query the accumulator to determine if any portion of the response has just finished,
		// via JustFinishedContent(), JustFinishedToolCall(), or JustFinishedRefusal() methods.
		// This pattern enables efficient granular event handling and incremental rendering as the stream proceeds.
		acc := openai.ChatCompletionAccumulator{}

		// holds the message to be processed and sent down through the Go chan
		//currentMessage := &ChatResponse{}

		// iterate SSE from OpenAI stream
		for stream.Next() {
			chunk := stream.Current()
			acc.AddChunk(chunk)

			delta := ""

			if content, ok := acc.JustFinishedContent(); ok {
				// send the final message.
				// Blocks on reader grabbing message off channel
				msgChan <- &core.Message{
					Content: content,
				}
			}

			// if using tool calls
			if tool, ok := acc.JustFinishedToolCall(); ok {
				// send message with tool call to msg chan.
				// blocks on message being consumed by consumer.
				msgChan <- &core.Message{
					ToolCalls: []*core.ToolCall{
						{
							ID:        "woof_stream_tool",
							Name:      tool.Name,
							Arguments: json.RawMessage(tool.Arguments),
						},
					},
				}
			}

			if refusal, ok := acc.JustFinishedRefusal(); ok {
				c.logger.V(0).Error(fmt.Errorf("open ai refusal hit"), "unhandled refusal stream finished", "refusal", refusal)
			}

			if len(chunk.Choices) > 0 {
				delta = chunk.Choices[0].Delta.Content
			}

			select {
			case deltaChan <- delta:
			case <-ctx.Done():
				errChan <- ctx.Err()
				return
			}
		}

		if err := stream.Err(); err != nil {
			errChan <- fmt.Errorf("stream error: %w", err)
		}
	}()

	return msgChan, deltaChan, errChan
}

// func (c *OpenAIClient) ResponseStreamSimple(ctx context.Context, req *ChatRequest) (<-chan *core.Message, <-chan string, <-chan error) {
// 	c.logger.V(1).Info("received response stream message request")

// 	msgChan := make(chan *core.Message)
// 	deltaChan := make(chan string)
// 	errChan := make(chan error, 1)

// 	openaiInput := responses.ResponseNewParamsInputUnion{
// 		OfInputItemList: []responses.ResponseInputItemUnionParam{},
// 	}

// 	for i, message := range req.Messages {
// 		responseItem := convertMessageToOpenAIResponseInputItem(message)
// 		fmt.Printf("responseItem %d - %v\n", i, responseItem)
// 		openaiInput.OfInputItemList = append(openaiInput.OfInputItemList, responseItem...)
// 	}

// 	// for _, message := range req.Messages {
// 	// 	if len(message.ToolCalls) > 0 {
// 	// 		for _, tc := range message.ToolCalls {
// 	// 			openaiMessages.OfInputItemList = append(openaiMessages.OfInputItemList,
// 	// 				responses.ResponseInputItemParamOfFunctionCall(string(tc.Arguments), tc.CallID, tc.Name),
// 	// 			)
// 	// 		}
// 	// 		continue
// 	// 	}

// 	// 	if len(message.ToolResult) > 0 {
// 	// 		for _, tr := range message.ToolResult {
// 	// 			var outStr string
// 	// 			switch v := tr.Output.(type) {
// 	// 			case string:
// 	// 				outStr = v
// 	// 			default:
// 	// 				if b, err := json.Marshal(v); err == nil {
// 	// 					outStr = string(b)
// 	// 				} else {
// 	// 					outStr = ""
// 	// 				}
// 	// 			}
// 	// 			openaiMessages.OfInputItemList = append(openaiMessages.OfInputItemList,
// 	// 				responses.ResponseInputItemParamOfFunctionCallOutput(tr.CallID, outStr),
// 	// 			)
// 	// 		}
// 	// 		continue
// 	// 	}

// 	// 	if len(message.ContentOutput) > 0 {
// 	// 		content := []responses.ResponseOutputMessageContentUnionParam{}
// 	// 		for _, co := range message.ContentOutput {
// 	// 			if co.Type == "reasoning" {
// 	// 				openaiMessages.OfInputItemList = append(openaiMessages.OfInputItemList,
// 	// 					responses.ResponseInputItemParamOfReasoning(message.ItemID, []responses.ResponseReasoningItemSummaryParam{}),
// 	// 				)
// 	// 				continue
// 	// 			}

// 	// 			switch co.Type {
// 	// 			case "refusal":
// 	// 				content = append(content, responses.ResponseOutputMessageContentUnionParam{OfRefusal: &responses.ResponseOutputRefusalParam{Refusal: co.Refusal}})
// 	// 			case "output_text":
// 	// 				content = append(content, responses.ResponseOutputMessageContentUnionParam{OfOutputText: &responses.ResponseOutputTextParam{Text: co.Text}})
// 	// 			}
// 	// 			// Provide a stable id that matches SDK pattern requirements
// 	// 			openaiMessages.OfInputItemList = append(openaiMessages.OfInputItemList,
// 	// 				responses.ResponseInputItemParamOfOutputMessage(content, message.ItemID, responses.ResponseOutputMessageStatusCompleted),
// 	// 			)
// 	// 		}
// 	// 	}

// 	// 	// Standard user/system/assistant messages
// 	// 	openaiMsg := responses.ResponseInputItemUnionParam{
// 	// 		OfMessage: &responses.EasyInputMessageParam{
// 	// 			Role:    responses.EasyInputMessageRole(string(message.Role)),
// 	// 			Content: responses.EasyInputMessageContentUnionParam{OfString: openai.String(message.Content)},
// 	// 		},
// 	// 	}
// 	// 	openaiMessages.OfInputItemList = append(openaiMessages.OfInputItemList, openaiMsg)
// 	// }

// 	// Build Responses tools from core tools
// 	tools := []responses.ToolUnionParam{}
// 	for _, tool := range req.Tools {
// 		tr, err := ToResponsesToolParam(tool)
// 		if err != nil {
// 			errChan <- fmt.Errorf("error converting responses tool: %w", err)
// 			close(msgChan)
// 			close(deltaChan)
// 			close(errChan)
// 			return msgChan, deltaChan, errChan
// 		}
// 		tools = append(tools, *tr)
// 	}

// 	c.logger.V(1).Info("kicking async go func for response stream", "input", openaiInput, "model", req.Model, "tools", tools)

// 	// If you plan to support tool calls later (as in the ChatCompletion streaming API), you will need to introduce an accumulator-type pattern into this code to robustly handle and reconstruct tool calls from the stream.
// 	//
// 	// Right now, the Responses streaming code is "simple": it reads delta text and, on completion, emits only regular message content. It does not extract or process tool calls at all.
// 	//
// 	// To handle tool calls in the future, you will need to adapt your streaming loop with logic similar to what the accumulator (`acc`) provides for ChatCompletion streams:
// 	//   - Parse each incoming streamed chunk (data := stream.Current()) for possible tool call updates (could be tool call start, arguments fragments, finish, etc., depending on API).
// 	//   - Use an accumulator object to collect and assemble partial tool call chunks into complete tool call structures (e.g., aggregate the name, arguments, ID, etc.).
// 	//   - When a tool call is fully formed (e.g., detected from the accumulator's state/method like `JustFinishedToolCall()`), emit a core.Message that represents the tool call, optionally placing the tool call details in the ToolCalls field of core.Message.
// 	//   - For content, use the same accumulator to gather content deltas/fragments if necessary.
// 	//   - Also handle "refusal" or error signals if the API supports refusal/stop tokens.
// 	//
// 	// In summary, to support tool calls, refactor your streaming code to:
// 	//   1. Maintain an accumulator object per streaming session.
// 	//   2. On each stream update, add the chunk to the accumulator (acc.AddChunk(data)).
// 	//   3. After adding each chunk, check accumulator state for actions:
// 	//      - If acc.JustFinishedContent(): emit a content message.
// 	//      - If acc.JustFinishedToolCall(): emit a tool call message.
// 	//      - If acc.JustFinishedRefusal(): log and/or handle as appropriate.
// 	//   4. Also forward delta fragments as needed.
// 	//   5. This logic provides robust handling of interleaved tool calls, content, and errors in the streaming data.
// 	//
// 	// The responses API may deliver tool calls differently from ChatCompletion (it may not even support streaming tool calls right now), so consult the most recent OpenAI responses API documentation for exactly how tool calls are surfaced in streaming responses.
// 	go func() {
// 		stream := c.client.Responses.NewStreaming(ctx, responses.ResponseNewParams{
// 			Input: openaiInput,
// 			Model: openai.ChatModel(req.Model),
// 			Tools: tools,
// 			Store: param.NewOpt(false),
// 		})

// 		defer close(msgChan)
// 		defer close(deltaChan)
// 		defer close(errChan)
// 		defer stream.Close()

// 		// Accumulators for function tool calls
// 		type toolKey struct {
// 			itemID      string
// 			outputIndex int64
// 		}
// 		// toolArgs := map[toolKey]string{}
// 		type toolCallState struct {
// 			tool_type string // enum: "function_call", "web_search_call"
// 			status    string // enum: "queued", "in_progress", "completed", "failed"
// 			id        string
// 			callID    string
// 			name      string
// 			arguments string
// 		}
// 		statesByIndex := map[int64]*toolCallState{}
// 		statesByItemID := map[string]*toolCallState{}

// 		for stream.Next() {
// 			data := stream.Current()

// 			// Forward text deltas when present
// 			if data.Delta != "" {
// 				select {
// 				case deltaChan <- data.Delta:
// 				case <-ctx.Done():
// 					errChan <- ctx.Err()
// 					return
// 				}
// 			}

// 			// Emit full text content when done
// 			if data.JSON.Text.Valid() {
// 				msgChan <- &core.Message{Content: data.Text}
// 			}

// 			// Handle function tool call streaming events
// 			switch data.Type {
// 			case "response.output_item.added":
// 				added := data.AsResponseOutputItemAdded()
// 				// Initialize function_call state when the model adds a new output item
// 				switch v := added.Item.AsAny().(type) {
// 				// case responses.ResponseReasoningItem:
// 				// 	msgChan <- &core.Message{MessageID: v.ID, ContentOutput: []*core.OutputText{{Type: "reasoning"}}}
// 				case responses.ResponseOutputMessage:
// 					contentOutput := []*core.OutputText{}
// 					// go through all the content in the v.Content
// 					for _, content := range v.Content {
// 						contentOutput = append(contentOutput, &core.OutputText{
// 							Type: "output_text",
// 							Text: content.Text,
// 							// Annotations: convertAnnotations(content.Annotations),
// 							Refusal: content.Refusal,
// 						})
// 					}
// 					msgChan <- &core.Message{ItemID: v.ID, ContentOutput: contentOutput}
// 				case responses.ResponseFunctionToolCall:
// 					st := &toolCallState{
// 						tool_type: "function_call",
// 						id:        v.ID,
// 						callID:    v.CallID,
// 						name:      v.Name,
// 						status:    string(v.Status),
// 						arguments: v.Arguments,
// 					}
// 					statesByIndex[added.OutputIndex] = st
// 					if v.ID != "" {
// 						statesByItemID[v.ID] = st
// 					}
// 				}
// 			case "response.output_item.done":
// 				c.logger.V(1).Info("response.output_item.done", "data", data)
// 				done := data.AsResponseOutputItemDone()
// 				switch v := done.Item.AsAny().(type) {
// 				case responses.ResponseReasoningItem:
// 					msgChan <- &core.Message{ItemID: v.ID, ContentOutput: []*core.OutputText{{Type: "reasoning"}}}
// 				case responses.ResponseOutputMessage:
// 					contentOutput := []*core.OutputText{}
// 					// go through all the content in the v.Content
// 					for _, content := range v.Content {
// 						contentOutput = append(contentOutput, &core.OutputText{
// 							Type: "output_text",
// 							Text: content.Text,
// 							// Annotations: convertAnnotations(content.Annotations),
// 							Refusal: content.Refusal,
// 						})
// 					}
// 					msgChan <- &core.Message{ItemID: v.ID, ContentOutput: contentOutput}
// 				case responses.ResponseFunctionToolCall:
// 					st, ok := statesByItemID[v.ID]
// 					if !ok {
// 						break
// 					}
// 					st.callID = v.CallID
// 					msgChan <- &core.Message{
// 						ToolCalls: []*core.ToolCall{
// 							{
// 								ID:        v.ID,
// 								CallID:    v.CallID,
// 								Type:      string(v.Type),
// 								Name:      v.Name,
// 								Arguments: json.RawMessage(v.Arguments),
// 							},
// 						},
// 					}
// 					delete(statesByItemID, st.id)
// 					delete(statesByIndex, done.OutputIndex)
// 				}
// 			}

// 			// case "response.function_call_arguments.delta":
// 			// 	// Safer: use typed accessor
// 			// 	evt := data.AsResponseFunctionCallArgumentsDelta()
// 			// 	k := toolKey{itemID: evt.ItemID, outputIndex: evt.OutputIndex}
// 			// 	toolArgs[k] += evt.Delta
// 			// 	if st, ok := statesByIndex[evt.OutputIndex]; ok {
// 			// 		st.arguments += evt.Delta
// 			// 	}
// 			// case "response.function_call_arguments.done":
// 			// 	c.logger.V(1).Info("response.function_call_arguments.done", "data", data)
// 			// 	evt := data.AsResponseFunctionCallArgumentsDone()
// 			// 	k := toolKey{itemID: evt.ItemID, outputIndex: evt.OutputIndex}
// 			// 	// Prefer finalized arguments from the DONE event; fallback to accumulated/state
// 			// 	args := evt.Arguments
// 			// 	if args == "" {
// 			// 		if st, ok := statesByIndex[evt.OutputIndex]; ok && st.arguments != "" {
// 			// 			args = st.arguments
// 			// 		} else {
// 			// 			args = toolArgs[k]
// 			// 		}
// 			// 	}
// 			// 	// Determine identifiers and name from state
// 			// 	name := evt.Name
// 			// 	id := evt.ItemID
// 			// 	callID := ""
// 			// 	if st, ok := statesByIndex[evt.OutputIndex]; ok {
// 			// 		if name == "" {
// 			// 			name = st.name
// 			// 		}
// 			// 		if st.id != "" {
// 			// 			id = st.id
// 			// 		}
// 			// 		callID = st.callID
// 			// 	}
// 			// 	// Prefer emitting with callID for downstream linking, else use item id
// 			// 	emitID := id
// 			// 	if callID != "" {
// 			// 		emitID = callID
// 			// 	}
// 			// 	msgChan <- &core.Message{
// 			// 		ToolCalls: []*core.ToolCall{
// 			// 			{ID: emitID, Name: name, Arguments: json.RawMessage(args)},
// 			// 		},
// 			// 	}
// 			// 	// Cleanup
// 			// 	delete(toolArgs, k)
// 			// 	if st, ok := statesByIndex[evt.OutputIndex]; ok {
// 			// 		delete(statesByItemID, st.id)
// 			// 		delete(statesByIndex, evt.OutputIndex)
// 			// 	}

// 		}

// 		if stream.Err() != nil {
// 			errChan <- stream.Err()
// 		}
// 	}()

// 	return msgChan, deltaChan, errChan
// }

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
		return ResponseResponse{}, err
	}

	// Extract assistant text content from non-streaming output
	content := ""
	for _, item := range res.Output { // []responses.ResponseOutputItemUnion
		switch v := item.AsAny().(type) {
		case responses.ResponseOutputMessage:
			for _, cpart := range v.Content {
				if cpart.Type == "output_text" && cpart.Text != "" {
					content += cpart.Text
				}
			}
		}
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
				Effort: shared.ReasoningEffort(*req.ReasoningEffort),
				// Summary: shared.ReasoningSummary(shared.ReasoningGenerateSummaryAuto),
			}
		}
		// MaxOutputTokens
		if req.MaxOutputTokens != nil {
			newParams.MaxOutputTokens = param.NewOpt(int64(*req.MaxOutputTokens))
		}
		// TopP
		if req.TopP != nil {
			newParams.TopP = param.NewOpt(*req.TopP)
		}

		c.logger.V(1).Info("newParams:::::::::: ", "newParams", newParams)
		stream := c.client.Responses.NewStreaming(ctx, newParams)

		defer close(msgChan)
		defer close(deltaChan)
		defer close(partChan)
		defer close(errChan)
		defer stream.Close()

		acc := NewResponseStreamAcc()

		for stream.Next() {
			data := stream.Current()

			// c.logger.V(1).Info("received::: data type", "dataType", data.Type)

			// forward typed deltas if present
			if data.Delta != "" {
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

			// add event to accumulator
			acc.Add(data)

			// // Surface terminal/structural signals directly so downstream can render reliably
			// if data.Type == "response.output_item.done" {
			// 	select {
			// 	case partChan <- &core.Part{Type: "response.output_item.done"}:
			// 	case <-ctx.Done():
			// 		errChan <- ctx.Err()
			// 		return
			// 	}
			// }

			if data.Type == "response.completed" {
				select {
				case partChan <- &core.Part{Type: "response.completed"}:
				case <-ctx.Done():
					errChan <- ctx.Err()
					return
				}
			}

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
				msgChan <- &core.Message{Metadata: &core.Metadata{ProviderProperties: map[string]string{"web_search_id": ws.ID}}}
			}

			// Emit finished image generation
			if ig, ok := acc.JustFinishedImageGeneration(); ok && ig != nil {
				msgChan <- &core.Message{Metadata: &core.Metadata{ProviderProperties: map[string]string{"image_generation_id": ig.ID}}}
			}

			// Emit finished file search
			if fs, ok := acc.JustFinishedFileSearch(); ok && fs != nil {
				msgChan <- &core.Message{Metadata: &core.Metadata{ProviderProperties: map[string]string{"file_search_id": fs.ID}}}
			}

		}

		if stream.Err() != nil {
			errChan <- stream.Err()
		}
	}()

	return msgChan, deltaChan, partChan, errChan
}
