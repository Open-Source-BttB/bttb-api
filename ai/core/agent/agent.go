package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/go-logr/logr"

	"bttb/ai/core"
	"bttb/ai/core/agent/bootstrap"
	"bttb/ai/core/memory/array"
	"bttb/jobs"
	"bttb/models"
)

// Agent represents a basic AI agent with its configuration and state
type Agent struct {
	// interfaces
	mem          core.MemoryBackend
	provider     core.Provider
	vecStore     core.VectorStorer
	systemPrompt string

	tools      ToolMap
	parameters map[string]interface{}

	maxSteps            int
	memoryWindowContext int

	logger *logr.Logger
}

// NewAgent creates a new agent with the given provider
func NewAgent(opts ...bootstrap.NewAgentConfigFunc) (*Agent, error) {
	conf := &bootstrap.NewAgentConfig{
		Provider:               nil,
		MaxSteps:               25,
		MaxMemoryWindowContext: 10,
		Tools:                  []*core.Tool{},
		SystemPrompt:           "You are a helpful assistant",
		Logger:                 nil,
		Memory:                 nil,
		Parameters:             map[string]interface{}{},
	}

	// Apply all option functions
	for _, opt := range opts {
		opt(conf)
	}

	// no provider set, return err
	if conf.Provider == nil {
		return nil, fmt.Errorf("no provider set")
	}

	// set a default logger if non provided
	if conf.Logger == nil {
		slogOpts := slog.HandlerOptions{
			AddSource: true,
			Level:     slog.Level(-1),
		}
		handler := slog.NewTextHandler(os.Stderr, &slogOpts)
		l := logr.FromSlogHandler(handler)
		conf.Logger = &l
	}

	// set the default memory if non provided
	if conf.Memory == nil {
		conf.Memory = array.NewArrayMemoryBackend()
	}

	agent := &Agent{
		provider:            conf.Provider,
		tools:               make(map[string]*core.Tool),
		vecStore:            conf.VecStore,
		mem:                 conf.Memory,
		maxSteps:            conf.MaxSteps,
		logger:              conf.Logger,
		systemPrompt:        conf.SystemPrompt,
		memoryWindowContext: conf.MaxMemoryWindowContext,
		parameters:          conf.Parameters,
	}

	// set tools
	for _, tool := range conf.Tools {
		agent.tools[tool.Name] = tool
	}

	if agent.vecStore != nil {
		agent.addVecStoreTools()
	}

	return agent, nil
}

func (a *Agent) addVecStoreTools() {
	// TODO - this json schema is, unfortunately, not valid for
	jsonSchema := `{
      "title": "searchVectorStore",
      "description": "Searches a connected vector store for relevant and related content",
      "type": "object",
      "properties": {
        "Query": {
          "description": "The query to use on the vector store",
          "type": "string"
        },
        "Limit": {
          "description": "The limit of returned content",
          "type": "number"
        }
      },
      "required": [
        "Query"
      ]
    }`

	// Register the vector searching functionality
	wrappedSearch, err := core.WrapToolFunction(a.vecStore.Search)
	if err != nil {
		panic(err)
	}

	err = a.AddTool(&core.Tool{
		Name:                "searchVectorStore",
		Description:         "Searches the connected vector store for similar, related content",
		WrappedToolFunction: wrappedSearch,
		JSONSchema:          []byte(jsonSchema),
	})
	if err != nil {
		panic(err)
	}
}

// Run implements the main agent loop
// func (a *Agent) Run(ctx context.Context, opts ...RunOptionFunc) (*AgentRunAggregator, error) {
// 	// Initialize with default options
// 	runOpts := &RunOptions{
// 		Input:         "Execute given tasks.",
// 		StopCondition: DefaultStopCondition,
// 		Images:        []*core.Image{},
// 	}

// 	// Apply all option functions
// 	for _, opt := range opts {
// 		opt(runOpts)
// 	}

// 	var id uint32 = 0
// 	a.prepareMemory(id)

// 	agg := NewAgentRunAggregator()
// 	m := &core.Message{
// 		ConversationID: runOpts.ConversationID,
// 		Role:           core.UserMessageRole,
// 		Content:        runOpts.Input,
// 		Images:         runOpts.Images,
// 	}
// 	agg.Push(m)

// 	err := a.mem.AddOne(m)
// 	if err != nil {
// 		panic(err)
// 	}

// 	for {
// 		a.logger.V(1).Info("retrieving messages from memory backend")
// 		messages, err := a.mem.GetMaxN(a.memoryWindowContext)
// 		if err != nil {
// 			panic(err)
// 		}

// 		a.logger.V(1).Info("sending messages", "messages", messages)

// 		respMessage, respErr := a.SendMessages(ctx, messages)
// 		agg.Push(respMessage)
// 		if respErr != nil {
// 			return agg, respErr
// 		}

// 		a.logger.V(1).Info("response message", "message", respMessage)

// 		err = a.mem.AddOne(respMessage)
// 		if err != nil {
// 			panic(err)
// 		}

// 		// Check stop condition
// 		if runOpts.StopCondition(agg) {
// 			a.logger.V(1).Info("reached stop condition", "steps", len(agg.Messages))
// 			return agg, nil
// 		}

// 		// Check max steps
// 		if len(agg.Messages) >= a.maxSteps {
// 			a.logger.V(-1).Info("exceeded max steps", "steps", len(agg.Messages))
// 			return agg, fmt.Errorf("exceeded maximum steps: %d - %d", len(agg.Messages), a.maxSteps)
// 		}

// 		// Call tools if tool calls were present
// 		if len(respMessage.ToolCalls) > 0 {
// 			toolResponses := a.executeToolCallsParallel(ctx, respMessage.ToolCalls)
// 			agg.Push(&core.Message{
// 				ToolResult: toolResponses,
// 			})
// 			a.mem.AddOne(&core.Message{
// 				ToolResult: toolResponses,
// 			})
// 		}
// 	}
// }

// func (a *Agent) prepareMemory(id uint32) {
// 	messages, err := a.mem.GetMaxN(1)
// 	if err != nil {
// 		panic(err)
// 	}
// 	if len(messages) > 0 {
// 		return
// 	}

// 	sysM := &core.Message{
// 		Role:       core.SystemMessageRole,
// 		Content:    a.systemPrompt,
// 		Images:     nil,
// 		ToolCalls:  nil,
// 		ToolResult: nil,
// 		Metadata:   nil,
// 	}
// 	err = a.mem.Add(sysM)
// 	if err != nil {
// 		panic(err)
// 	}
// }

type StreamRunnerResults struct {
	AggChan   <-chan AgentRunAggregator
	DeltaChan <-chan *core.Delta
	PartChan  <-chan *core.Part
	ErrChan   <-chan error
}

// RunStream runs the agent and streams the results
// @param ctx context.Context
// @param opts ...RunOptionFunc
// @return *StreamRunnerResults
func (a *Agent) RunStream(ctx context.Context, opts ...RunOptionFunc) *StreamRunnerResults {
	// Initialize with default options
	runOpts := &RunOptions{
		Input:          "Execute given tasks.",
		ConversationID: "",
		RetryMessageID: 0,
		StopCondition:  DefaultStopCondition,
		Images:         []*core.Image{},
		Parameters:     map[string]interface{}{},
	}

	// Apply all option functions
	for _, opt := range opts {
		opt(runOpts)
	}

	// buffered, non-blocking channels
	// Buffered so turn-response can interleave reads with delta/part; non-blocking sends still drop when full.
	outAggChan := make(chan AgentRunAggregator, 64)
	outDeltaChan := make(chan *core.Delta, 10)
	outPartChan := make(chan *core.Part, 10)
	outErrChan := make(chan error, 10)

	result := &StreamRunnerResults{
		AggChan:   outAggChan,
		DeltaChan: outDeltaChan,
		PartChan:  outPartChan,
		ErrChan:   outErrChan,
	}

	// init aggregator and memory with the initial user message
	agg := NewAgentRunAggregator()
	var retryMessage *core.Message = nil
	if runOpts.RetryMessageID != 0 {
		var getErr error
		retryMessage, getErr = a.mem.GetByID(runOpts.RetryMessageID)
		a.logger.V(1).Info("retrieved retry message", "retryMessage", retryMessage)
		if getErr != nil {
			panic(getErr)
		}
		runOpts.RetryMessageID = 0
		agg.Push(retryMessage)
	} else {
		m := &core.Message{
			ConversationID: runOpts.ConversationID,
			Role:           core.UserMessageRole,
			Content:        runOpts.Input,
			Images:         runOpts.Images,
		}
		agg.Push(m)
		err := a.mem.Add(m)
		if err != nil {
			panic(err)
		}
	}

	a.logger.V(1).Info("kicking run streamer")

	go func() {
		defer close(outAggChan)
		defer close(outDeltaChan)
		defer close(outPartChan)
		defer close(outErrChan)

		// This select block sends the initial state of the aggregator containing the conversation so far
		// (typically just the user's input initially) to outAggChan, which is a channel for agent state snapshots.
		// The non-blocking select (with default) ensures this send doesn't block if there is no listener.
		// This happens at the start of every main loop execution and gives downstream consumers immediate access
		// to the current state of the conversation run, helping with things like progressive UI updates or logging.
		select {
		case outAggChan <- *agg:
			// Successfully sent initial aggregation state to listener
		default:
			// Skip sending if there is no listener to receive the initial state (avoids blocking forever)
		}

		var respMessage = &core.Message{
			ConversationID: runOpts.ConversationID,
			Role:           core.AssistantMessageRole,
			Content:        "",
		}
		var respErr error

		// MAIN LOOP: each iteration sends the full convo/message history to the model.
		// This main loop will "stop"/exit in any of the following situations:
		// - If respErr is set (the provider or stream returned an error), the loop returns.
		// - If the provided stop condition is met (runOpts.StopCondition(agg)), the loop returns.
		// - If the maximum allowed steps is exceeded (len(agg.Messages) >= a.maxSteps), the loop returns with an error.
		// - If the context is cancelled (ctx.Done()) during streaming, the loop returns.
		// Otherwise, the loop will continue if there are tool calls in the response message, executing them, updating memory/aggregator,
		// and sending the expanded message list to the model again. If no tool calls remain, the stop condition or max steps will eventually break the loop.

		for {
			// 1. Gather the current conversation from memory (including tool results if any).
			messages, err := a.mem.GetMaxN(50)
			if err != nil {
				panic(err)
			}

			// Prepend system prompt as first message.
			messages = append([]*core.Message{{
				Role:    core.SystemMessageRole,
				Content: a.systemPrompt,
			}}, messages...)

			a.logger.V(1).Info("messages", "messages", messages)

			// 2. Send all messages to the LLM/model (this is the next 'round'), get streaming output channels.
			msgChan, deltaChan, partChan, errChan := a.SendMessageStream(ctx, messages)

			var localMessage *core.Message = nil

			// 3. Listen for events from msgChan/deltaChan/errChan.
			for {
				allClosed := msgChan == nil && deltaChan == nil && partChan == nil && errChan == nil
				if allClosed {
					break
				}

				select {
				case msg, ok := <-msgChan:
					if !ok {
						a.logger.V(1).Info("send message message chan closed")
						msgChan = nil
						continue
					}
					if msg != nil {
						if localMessage == nil {
							localMessage = msg
						} else {
							if msg.Content != "" {
								localMessage.Content += msg.Content
							}
							if len(msg.ToolCalls) > 0 {
								if localMessage.ToolCalls == nil {
									localMessage.ToolCalls = make([]*core.ToolCall, 0, len(msg.ToolCalls))
								}
								localMessage.ToolCalls = append(localMessage.ToolCalls, msg.ToolCalls...)
							}
							if msg.Role != "" {
								localMessage.Role = msg.Role
							}
							if msg.Metadata != nil {
								if localMessage.Metadata == nil {
									localMessage.Metadata = &core.Metadata{}
								}
								if msg.Metadata.Timestamp != (time.Time{}) {
									localMessage.Metadata.Timestamp = msg.Metadata.Timestamp
								}
								if msg.Metadata.Source != "" {
									localMessage.Metadata.Source = msg.Metadata.Source
								}
								if msg.Metadata.RequestID != 0 {
									localMessage.Metadata.RequestID = msg.Metadata.RequestID
								}
								if len(msg.Metadata.Errors) > 0 {
									localMessage.Metadata.Errors = append(localMessage.Metadata.Errors, msg.Metadata.Errors...)
								}
								if len(msg.Metadata.ProviderProperties) > 0 {
									if localMessage.Metadata.ProviderProperties == nil {
										localMessage.Metadata.ProviderProperties = map[string]any{}
									}
									for k, v := range msg.Metadata.ProviderProperties {
										localMessage.Metadata.ProviderProperties[k] = v
									}
								}
							}
						}
					}

				case part, ok := <-partChan:
					if !ok {
						a.logger.V(1).Info("send message part chan closed")
						partChan = nil
						continue
					}
					if part != nil {
						a.logger.Info("received part ", "part", part)
						select {
						case outPartChan <- part:
						default:
							// Skip if no one is listening
						}
					}

				case delta, ok := <-deltaChan:
					if !ok {
						a.logger.V(1).Info("send message delta chan closed")
						deltaChan = nil
						continue
					}

					if delta != nil {
						select {
						case outDeltaChan <- delta:
						default:
							// Skip if no one is listening
						}
					}

				case err, ok := <-errChan:
					if !ok {
						a.logger.V(1).Info("send message err chan closed")
						errChan = nil
						continue
					}
					if err != nil {
						respErr = err
						// Forward error to output channel (non-blocking)
						select {
						case outErrChan <- err:
						default:
							// Skip if no one is listening
						}
					}

				case <-ctx.Done():
					select {
					case outErrChan <- ctx.Err():
					default:
						// Skip if no one is listening
					}

					return
				}
			}

			// If we got a response message, add it to aggregator and memory.
			if localMessage != nil {
				agg.Push(localMessage)
				if respMessage.ID == 0 {
					respMessage.Content = localMessage.Content
					respMessage.ToolCalls = localMessage.ToolCalls
					err = a.mem.AddOne(respMessage)
					if err != nil {
						panic(err)
					}
				} else {
					respMessage.Content += localMessage.Content
					if localMessage.ToolCalls != nil {
						if respMessage.ToolCalls == nil {
							respMessage.ToolCalls = make([]*core.ToolCall, 0)
						}
						respMessage.ToolCalls = append(respMessage.ToolCalls, localMessage.ToolCalls...)
					}
					err = a.mem.Update(respMessage)
					if err != nil {
						panic(err)
					}
				}

				if retryMessage != nil {
					a.logger.V(1).Info("updating retry message", "retryMessage", retryMessage)
					var errString string
					if retryMessage.Error != nil {
						errString = retryMessage.Error.Error()
					} else if respErr != nil {
						errString = respErr.Error()
					} else {
						errString = "Unknown error"
					}

					// Move error to Metadata.Errors for debug, then clear Error
					if retryMessage.Metadata == nil {
						retryMessage.Metadata = &core.Metadata{}
					}
					if retryMessage.Metadata.Errors == nil {
						retryMessage.Metadata.Errors = []core.ErrorInfo{}
					}
					retryMessage.Metadata.Errors = append(retryMessage.Metadata.Errors, core.ErrorInfo{
						Error:     errString,
						Timestamp: time.Now(),
					})
					retryMessage.Error = nil // Clear the .Error field

					a.logger.V(1).Info("added error to retryMessage.Metadata.Errors", "errString", errString)
					a.logger.V(1).Info("updating retry message in memory", "retryMessage", retryMessage)
					err = a.mem.Update(retryMessage)
					if err != nil {
						panic(err)
					}
					retryMessage = nil
				}

				// Summarization trigger (skipped for guest trial conversations).
				if ctx.Value("skip_conversation_summary") != true {
					threshold := 3
					if v := os.Getenv("SUMMARY_TURN_THRESHOLD"); v != "" {
						if iv, err := strconv.Atoi(v); err == nil && iv > 0 {
							threshold = iv
						}
					}
					unsum, _ := models.ListUnsummarized(runOpts.ConversationID, 1000)
					if len(unsum) >= threshold {
						jobs.EnqueueSummarizeConversation(runOpts.ConversationID)
					}
				}

				select {
				case outAggChan <- *agg:
				default:
					// Skip if no one is listening
				}
			}

			// If there was an error, return
			if respErr != nil {
				// The loop stops here if any error occurred while streaming the response.
				lastmessage := messages[len(messages)-1]
				if lastmessage.ID != 0 {
					lastmessage.Error = respErr
					err = a.mem.Update(lastmessage)
					if err != nil {
						panic(err)
					}
				}
				return
			}

			// Safety stop: avoid looping when the round yields no content or tool calls.
			if localMessage == nil || (localMessage.Content == "" && len(localMessage.ToolCalls) == 0) {
				a.logger.V(1).Info("no content or tool calls received; stopping to avoid loop")
				return
			}

			// Check stop condition
			if runOpts.StopCondition(agg) {
				// The loop stops here if the externally provided "stop condition" function returns true for this run.
				a.logger.V(1).Info("reached stop condition", "steps", len(agg.Messages))
				return
			}

			// Check max steps
			if len(agg.Messages) >= a.maxSteps {
				// The loop stops here if the agent exceeds the allowed number of conversational steps.
				respErr = fmt.Errorf("exceeded maximum steps: %d - %d", len(agg.Messages), a.maxSteps)
				select {
				case outErrChan <- respErr:
				default:
				}
				return
			}

			// 4. --- KEY RECURSIVE TOOL CALL SECTION ---
			// If respMessage contains tool calls, execute tools and add results to memory.
			// The outer `for` loop continues ONLY IF there are pending tool calls, otherwise it will hit a return via the above stop checks.
			if len(localMessage.ToolCalls) > 0 {
				toolResponses := a.executeToolCallsParallel(ctx, localMessage.ToolCalls)
				// Add toolResponses to aggregator and memory
				agg.Push(&core.Message{
					ToolResult: toolResponses,
				})

				a.logger.V(1).Info("updating memory", "id", respMessage.ID, "toolResponses", toolResponses)
				if respMessage.ToolResult == nil {
					respMessage.ToolResult = make([]*core.ToolResult, 0)
				}
				respMessage.ToolResult = append(respMessage.ToolResult, toolResponses...)
				a.mem.Update(respMessage)

				// Send updated aggregator after tool execution (before next LLM round)
				select {
				case outAggChan <- *agg:
				default:
				}
				// Loop continues for further turns if more tool calls arise.
			}
			// If there are no tool calls, and we did not hit another stopping condition already, loop will continue,
			// but on the next round there will be no new tool results, so the stop condition or max steps will likely apply.
		}
	}()

	return result
}

// SendMessage sends a message to the agent and gets a response
func (a *Agent) SendMessages(ctx context.Context, m []*core.Message) (*core.Message, error) {
	toolSlice := make([]*core.Tool, 0, len(a.tools))
	for _, tool := range a.tools {
		toolSlice = append(toolSlice, tool)
	}

	genOpts := &core.GenerateOptions{
		Messages: m,
		Tools:    toolSlice,
	}
	a.applyOptionalParams(genOpts)

	a.logger.V(1).Info("sending message with generate options", "genOpts", genOpts)
	response, err := a.provider.Generate(ctx, genOpts)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// SendMessage sends a message to the agent and gets a response
func (a *Agent) SendMessageStream(ctx context.Context, m []*core.Message) (
	<-chan *core.Message,
	<-chan *core.Delta,
	<-chan *core.Part,
	<-chan error,
) {
	toolSlice := make([]*core.Tool, 0, len(a.tools))
	for _, tool := range a.tools {
		toolSlice = append(toolSlice, tool)
	}

	genOpts := &core.GenerateOptions{
		Messages: m,
		Tools:    toolSlice,
	}
	a.applyOptionalParams(genOpts)

	a.logger.V(1).Info("sending message with generate options",
		"messages", len(genOpts.Messages),
		"tools", toolNames(genOpts.Tools),
		"temperature", genOpts.Temperature,
		"top_p", genOpts.TopP,
		"max_output_tokens", genOpts.MaxOutputTokens,
		"reasoning_effort", genOpts.ReasoningEffort,
		"thinking", genOpts.Thinking,
		"thinking_budget", genOpts.ThinkingBudget,
		"thinking_level", genOpts.ThinkingLevel,
		"web_search", genOpts.WebSearch,
	)
	return a.provider.GenerateStream(ctx, genOpts)
}

func toolNames(tools []*core.Tool) []string {
	if len(tools) == 0 {
		return nil
	}
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		if tool == nil || tool.Name == "" {
			continue
		}
		names = append(names, tool.Name)
	}
	return names
}

// applyOptionalParams safely extracts optional generation parameters from a.parameters
// and applies them to the provided GenerateOptions.
func (a *Agent) applyOptionalParams(genOpts *core.GenerateOptions) {
	if a.parameters == nil {
		return
	}
	// temperature
	if v, ok := a.parameters["temperature"]; ok && v != nil {
		switch t := v.(type) {
		case *float64:
			genOpts.Temperature = t
		case float64:
			val := t
			genOpts.Temperature = &val
		case *int64:
			if t != nil {
				val := float64(*t)
				genOpts.Temperature = &val
			}
		case int64:
			val := float64(t)
			genOpts.Temperature = &val
		case *int:
			if t != nil {
				val := float64(*t)
				genOpts.Temperature = &val
			}
		case int:
			val := float64(t)
			genOpts.Temperature = &val
		}
	}
	// max_output_tokens
	if v, ok := a.parameters["max_output_tokens"]; ok && v != nil {
		switch t := v.(type) {
		case *int64:
			genOpts.MaxOutputTokens = t
		case int64:
			val := t
			genOpts.MaxOutputTokens = &val
		case *int:
			if t != nil {
				val := int64(*t)
				genOpts.MaxOutputTokens = &val
			}
		case int:
			val := int64(t)
			genOpts.MaxOutputTokens = &val
		case *float64:
			if t != nil {
				val := int64(*t)
				genOpts.MaxOutputTokens = &val
			}
		case float64:
			val := int64(t)
			genOpts.MaxOutputTokens = &val
		}
	}
	// reasoning_effort
	if v, ok := a.parameters["reasoning_effort"]; ok && v != nil {
		switch t := v.(type) {
		case *string:
			genOpts.ReasoningEffort = t
		case string:
			val := t
			genOpts.ReasoningEffort = &val
		}
	}
	// thinking
	if v, ok := a.parameters["thinking"]; ok && v != nil {
		switch t := v.(type) {
		case *bool:
			genOpts.Thinking = t
		case bool:
			val := t
			genOpts.Thinking = &val
		}
	}
	// thinking_budget
	if v, ok := a.parameters["thinking_budget"]; ok && v != nil {
		switch t := v.(type) {
		case *int64:
			genOpts.ThinkingBudget = t
		case int64:
			val := t
			genOpts.ThinkingBudget = &val
		case *int:
			if t != nil {
				val := int64(*t)
				genOpts.ThinkingBudget = &val
			}
		case int:
			val := int64(t)
			genOpts.ThinkingBudget = &val
		case *float64:
			if t != nil {
				val := int64(*t)
				genOpts.ThinkingBudget = &val
			}
		case float64:
			val := int64(t)
			genOpts.ThinkingBudget = &val
		}
	}
	// thinking_level
	if v, ok := a.parameters["thinking_level"]; ok && v != nil {
		switch t := v.(type) {
		case *string:
			genOpts.ThinkingLevel = t
		case string:
			val := t
			genOpts.ThinkingLevel = &val
		}
	}
	// top_p
	if v, ok := a.parameters["top_p"]; ok && v != nil {
		switch t := v.(type) {
		case *float64:
			genOpts.TopP = t
		case float64:
			val := t
			genOpts.TopP = &val
		case *int64:
			if t != nil {
				val := float64(*t)
				genOpts.TopP = &val
			}
		case int64:
			val := float64(t)
			genOpts.TopP = &val
		case *int:
			if t != nil {
				val := float64(*t)
				genOpts.TopP = &val
			}
		case int:
			val := float64(t)
			genOpts.TopP = &val
		}
	}
	// web_search
	if v, ok := a.parameters["web_search"]; ok && v != nil {
		switch t := v.(type) {
		case *bool:
			genOpts.WebSearch = t
		case bool:
			val := t
			genOpts.WebSearch = &val
		}
	}
}

// CallTool sends a message to the agent and gets a response
func (a *Agent) CallTool(ctx context.Context, tc *core.ToolCall) (*core.ToolResult, error) {
	// Find the corresponding tool
	var toolToCall *core.Tool

	for _, t := range a.tools {
		if t.Name == tc.Name {
			toolToCall = t
			break
		}
	}

	if toolToCall == nil {
		return nil, fmt.Errorf("tool %s not found", tc.Name)
	}

	// Call the tool
	result, err := toolToCall.WrappedToolFunction(ctx, []byte(tc.Arguments))
	if err != nil {
		return nil, fmt.Errorf("tool execution failed: %w", err)
	}

	var outputType string
	switch tc.Type {
	case "function_call":
		outputType = "function_call_output"
	case "web_search":
		outputType = "web_search_output"
	}

	// Add the tool response to messages
	return &core.ToolResult{
		Type:   outputType,
		CallID: tc.CallID,
		Status: "completed",
		Output: result,
	}, nil
}

// AddTool adds a tool to the agent's available tools
func (a *Agent) AddTool(tool *core.Tool) error {
	if tool.Name == "" {
		return errors.New("tool must have a name")
	}

	if tool.WrappedToolFunction == nil {
		return errors.New("tool must have a function")
	}

	a.tools[tool.Name] = tool

	return nil
}

// Example stop condition
func DefaultStopCondition(agg *AgentRunAggregator) bool {
	// Stop if no tool calls were made and we got a response
	if len(agg.Messages) != 0 {
		if len(agg.Messages[len(agg.Messages)-1].ToolCalls) == 0 && len(agg.Messages[len(agg.Messages)-1].Content) != 0 {
			return true
		}
	}

	return false
}

// executeToolCallsParallel executes multiple tool calls in parallel using WaitGroup
func (a *Agent) executeToolCallsParallel(ctx context.Context, toolCalls []*core.ToolCall) []*core.ToolResult {
	var wg sync.WaitGroup
	responses := make([]*core.ToolResult, len(toolCalls))

	for i, toolCall := range toolCalls {
		wg.Add(1)

		// Launch each tool call in its own goroutine
		go func(i int, tc *core.ToolCall) {
			defer wg.Done()

			a.logger.V(1).Info("calling tool",
				"tool", tc.Name,
				"type", tc.Type,
				"callID", tc.CallID)

			toolResp, internalErr := a.CallTool(ctx, tc)

			// handle the internal tool calling error
			// (this is different from errors related to LLM hallucinations like
			// improperly formatted json or missing required params)
			if internalErr != nil {
				a.logger.V(-1).Info("tool execution failed",
					"tool", tc.Name,
					"error", internalErr)

				toolResp = &core.ToolResult{
					CallID: tc.CallID,
					Error:  fmt.Sprintf("internal error executing tool %s: %v", tc.Name, internalErr),
				}
			}

			a.logger.V(1).Info("tool response message", "message", toolResp)
			responses[i] = toolResp
		}(i, toolCall)
	}

	// Wait for all tool calls to complete
	wg.Wait()
	return responses
}
