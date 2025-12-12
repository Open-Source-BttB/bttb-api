package client

import "bttb/ai/core"

// ChatRequest represents a request to the chat endpoint
type ChatRequest struct {
	Model           string
	Messages        []*core.Message
	Tools           []*core.Tool
	Temperature     *float64
	TopP            *float64
	MaxOutputTokens *int64
	ReasoningEffort *string // Maps to Gemini thinking configuration
}

// ChatResponse represents a response from the chat endpoint
type ChatResponse struct {
	Message core.Message
	Model   string
}
