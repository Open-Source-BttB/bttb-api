package client

import "bttb/ai/core"

// ChatRequest represents a request to the chat endpoint
type ChatRequest struct {
	Model     string
	Messages  []*core.Message
	Tools     []*core.Tool
	WebSearch *bool
	// Parameters map[string]interface{}
	Temperature     *float64
	ReasoningEffort *string
	MaxOutputTokens *int64
	TopP            *float64
}

// ChatResponse represents a response from the chat endpoint
type ChatResponse struct {
	Message core.Message
	Model   string
}

// ResponseRequest represents a request to the Responses API
type ResponseRequest struct {
	Model     string
	Messages  []*core.Message
	Tools     []*core.Tool
	WebSearch *bool
}

// ResponseResponse represents a response from the Responses API
type ResponseResponse struct {
	Message core.Message
	Model   string
}
