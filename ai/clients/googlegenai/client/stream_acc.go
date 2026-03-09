package client

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"bttb/ai/core"

	"google.golang.org/genai"
)

// GeminiStreamAcc aggregates Gemini streaming events into higher-level units.
// Simplified implementation for basic text streaming.
type GeminiStreamAcc struct {
	// Text accumulation
	textBuilder strings.Builder
	// Thought/summary accumulation
	thoughtBuilder strings.Builder

	// Completion flags
	finished bool

	// Tracks how much text has already been emitted as deltas
	lastEmittedLen int
	// Tracks how much thought text has already been emitted as deltas
	lastThoughtEmittedLen int

	// Accumulated function calls
	toolCalls []*core.ToolCall

	// Fallback counter for tool calls without IDs
	nextToolCallID int

	// Provider metadata accumulated from grounded/search responses.
	providerProperties map[string]any
	metadataEmitted    bool
}

// NewGeminiStreamAcc creates a new accumulator instance
func NewGeminiStreamAcc() *GeminiStreamAcc {
	return &GeminiStreamAcc{
		providerProperties: map[string]any{},
	}
}

// Add processes a streaming chunk from Gemini
func (acc *GeminiStreamAcc) Add(chunk *genai.GenerateContentResponse) {
	if chunk == nil || len(chunk.Candidates) == 0 {
		return
	}

	candidate := chunk.Candidates[0]
	acc.captureCandidateMetadata(candidate)
	if candidate.Content == nil {
		return
	}

	for _, part := range candidate.Content.Parts {
		if part == nil {
			continue
		}
		// For readable logging, pretty-print the part as JSON if possible, fallback to %+v
		func() {
			b, err := json.MarshalIndent(part, "", "  ")
			if err == nil {
				log.Println("GEMINI:: part", string(b))
			} else {
				log.Printf("GEMINI:: part (fallback) %+v\n", part)
			}
		}()
		if part.FunctionCall != nil {
			call := part.FunctionCall
			args, err := json.Marshal(call.Args)
			if err != nil {
				args = nil
			}
			callID := call.ID
			if callID == "" {
				callID = fmt.Sprintf("gemini_call_%d", acc.nextToolCallID)
				acc.nextToolCallID++
			}
			acc.toolCalls = append(acc.toolCalls, &core.ToolCall{
				ID:               callID,
				CallID:           callID,
				Name:             call.Name,
				Arguments:        json.RawMessage(args),
				ThoughtSignature: part.ThoughtSignature,
			})
			continue
		}
		if part.Text == "" {
			continue
		}
		if part.Thought {
			acc.thoughtBuilder.WriteString(part.Text)
			continue
		}
		acc.textBuilder.WriteString(part.Text)
	}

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
		acc.lastEmittedLen = 0
		return content, true
	}
	return "", false
}

// JustFinishedThoughtSummary returns accumulated thought text if complete.
func (acc *GeminiStreamAcc) JustFinishedThoughtSummary() (string, bool) {
	if acc.finished && acc.thoughtBuilder.Len() > 0 {
		content := acc.thoughtBuilder.String()
		acc.thoughtBuilder.Reset()
		acc.lastThoughtEmittedLen = 0
		return content, true
	}
	return "", false
}

// GetAllToolCalls returns all accumulated function calls.
func (acc *GeminiStreamAcc) GetAllToolCalls() []*core.ToolCall {
	if len(acc.toolCalls) == 0 {
		return nil
	}
	toolCalls := acc.toolCalls
	acc.toolCalls = nil
	return toolCalls
}

// IsFinished returns whether the stream has completed
func (acc *GeminiStreamAcc) IsFinished() bool {
	return acc.finished
}

// GetDelta returns only the newly accumulated text since last call.
func (acc *GeminiStreamAcc) GetDelta() string {
	current := acc.textBuilder.String()
	if acc.lastEmittedLen >= len(current) {
		return ""
	}
	delta := current[acc.lastEmittedLen:]
	acc.lastEmittedLen = len(current)
	return delta
}

// GetThoughtDelta returns only the newly accumulated thought text since last call.
func (acc *GeminiStreamAcc) GetThoughtDelta() string {
	current := acc.thoughtBuilder.String()
	if acc.lastThoughtEmittedLen >= len(current) {
		return ""
	}
	delta := current[acc.lastThoughtEmittedLen:]
	acc.lastThoughtEmittedLen = len(current)
	return delta
}

func (acc *GeminiStreamAcc) JustFinishedProviderProperties() (map[string]any, bool) {
	if !acc.finished || acc.metadataEmitted || len(acc.providerProperties) == 0 {
		return nil, false
	}
	acc.metadataEmitted = true
	out := map[string]any{}
	for k, v := range acc.providerProperties {
		out[k] = v
	}
	return out, true
}

func (acc *GeminiStreamAcc) captureCandidateMetadata(candidate *genai.Candidate) {
	if candidate == nil {
		return
	}
	if m := toJSONObject(candidate.GroundingMetadata); m != nil {
		acc.providerProperties["grounding_metadata"] = m
	}
	if m := toJSONObject(candidate.CitationMetadata); m != nil {
		acc.providerProperties["citation_metadata"] = m
	}
	if m := toJSONObject(candidate.URLContextMetadata); m != nil {
		acc.providerProperties["url_context_metadata"] = m
	}
}

func toJSONObject(v any) map[string]any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return nil
	}
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
