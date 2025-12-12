package client

import (
	"strings"

	"bttb/ai/core"

	"google.golang.org/genai"
)

// GeminiStreamAcc aggregates Gemini streaming events into higher-level units.
// Simplified implementation for basic text streaming.
type GeminiStreamAcc struct {
	// Text accumulation
	textBuilder strings.Builder

	// Completion flags
	finished bool
}

// NewGeminiStreamAcc creates a new accumulator instance
func NewGeminiStreamAcc() *GeminiStreamAcc {
	return &GeminiStreamAcc{}
}

// Add processes a streaming chunk from Gemini
func (acc *GeminiStreamAcc) Add(chunk *genai.GenerateContentResponse) {
	if chunk == nil || len(chunk.Candidates) == 0 {
		return
	}

	candidate := chunk.Candidates[0]
	if candidate.Content == nil {
		return
	}

	// For now, accumulate any text content
	// TODO: Implement proper part type handling
	acc.textBuilder.WriteString(chunk.Text())

	// Check if this is the final chunk
	if candidate.FinishReason != "" {
		acc.finished = true
	}
}

// JustFinishedContent returns accumulated text if content is complete
func (acc *GeminiStreamAcc) JustFinishedContent() (string, bool) {
	if acc.finished && acc.textBuilder.Len() > 0 {
		content := acc.textBuilder.String()
		acc.textBuilder.Reset()
		return content, true
	}
	return "", false
}

// GetAllToolCalls returns all accumulated function calls (empty for now)
func (acc *GeminiStreamAcc) GetAllToolCalls() []*core.ToolCall {
	return nil // TODO: Implement when function calls are supported
}

// IsFinished returns whether the stream has completed
func (acc *GeminiStreamAcc) IsFinished() bool {
	return acc.finished
}

// GetCurrentText returns the currently accumulated text (for partial updates)
func (acc *GeminiStreamAcc) GetCurrentText() string {
	return acc.textBuilder.String()
}
