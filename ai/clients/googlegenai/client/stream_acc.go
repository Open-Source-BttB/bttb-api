package client

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"bttb/ai/core"

	"google.golang.org/genai"
)

const maxThoughtChunks = 100

// GeminiStreamAcc aggregates Gemini streaming events into higher-level units.
// It tracks thought-block transitions so the Gemini client can emit the same
// SSE event sequence as the OpenAI client (reasoning_summary_part.added,
// reasoning_summary_text.delta, reasoning_summary_part.done, output_text.delta).
type GeminiStreamAcc struct {
	textBuilder    strings.Builder
	thoughtBuilder strings.Builder

	finished bool

	// Terminal outcome / error (e.g. safety block or truncated response).
	finishReason  string
	terminalError string

	lastEmittedLen        int
	lastThoughtEmittedLen int

	thoughtChunkCount int

	toolCalls      []*core.ToolCall
	nextToolCallID int
	hadToolCalls   bool
	hadText        bool

	providerProperties map[string]any
	metadataEmitted    bool

	// Thought block lifecycle — per-Add() transition signals.
	inThoughtBlock     bool
	justStartedThought bool
	justEndedThought   bool
	endedThoughtText   string
}

// NewGeminiStreamAcc creates a new accumulator instance
func NewGeminiStreamAcc() *GeminiStreamAcc {
	return &GeminiStreamAcc{
		providerProperties: map[string]any{},
	}
}

// Add processes a streaming chunk from Gemini and detects thought-block
// transitions (start / end) so the caller can emit the correct SSE events.
func (acc *GeminiStreamAcc) Add(chunk *genai.GenerateContentResponse) {
	acc.justStartedThought = false
	acc.justEndedThought = false
	acc.endedThoughtText = ""

	if chunk == nil || len(chunk.Candidates) == 0 {
		return
	}

	candidate := chunk.Candidates[0]
	acc.captureCandidateMetadata(candidate)

	if candidate.Content != nil {
		for _, part := range candidate.Content.Parts {
			if part == nil {
				continue
			}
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
			acc.hadToolCalls = true
				if acc.inThoughtBlock {
					acc.endThoughtBlock()
				}
				continue
			}
			if part.Text == "" {
				continue
			}
			if part.Thought {
				acc.thoughtChunkCount++
				if !acc.inThoughtBlock {
					acc.inThoughtBlock = true
					acc.justStartedThought = true
				}
				acc.thoughtBuilder.WriteString(part.Text)
		} else {
			if acc.inThoughtBlock {
				acc.endThoughtBlock()
			}
			acc.textBuilder.WriteString(part.Text)
			acc.hadText = true
		}
		}
	}

	if candidate.FinishReason != "" {
		acc.finishReason = string(candidate.FinishReason)
		acc.finished = true
		if acc.inThoughtBlock {
			acc.endThoughtBlock()
		}

		// If the model finished but never produced text or tool calls across the
		// entire stream, treat it as a terminal error. We check hadText/hadToolCalls
		// (lifetime flags) instead of the current buffer, because GetAllToolCalls()
		// drains acc.toolCalls between chunks.
		if !acc.hadText && !acc.hadToolCalls {
			fr := strings.ToLower(strings.TrimSpace(string(candidate.FinishReason)))
			switch fr {
			case "safety", "blocked", "block", "content_filter", "content_filtering":
				acc.terminalError = "I can't help with that request. Try rephrasing or asking about a different topic."
			case "recitation", "copyright":
				acc.terminalError = "I can't complete that request because it may reproduce copyrighted content. Try asking for a summary instead."
			default:
				// Unknown finish reason with no usable output.
				acc.terminalError = "The model finished without producing a response. Please try again."
			}
		}
	}

	if !acc.finished && acc.thoughtChunkCount >= maxThoughtChunks && !acc.hadText && !acc.hadToolCalls {
		log.Printf("GEMINI:: WARN: thinking exceeded %d chunks without content; forcing finish", maxThoughtChunks)
		acc.finished = true
		if acc.inThoughtBlock {
			acc.endThoughtBlock()
		}
		if acc.terminalError == "" {
			acc.terminalError = "The model spent too long thinking without producing a response. Try adjusting the thinking settings."
		}
	}
}

func (acc *GeminiStreamAcc) endThoughtBlock() {
	acc.inThoughtBlock = false
	acc.justEndedThought = true
	acc.endedThoughtText = acc.thoughtBuilder.String()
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

// ThoughtBlockJustStarted returns true on the Add() call where the first
// thought part of a new block arrived (transition: not-in-thought → thought).
func (acc *GeminiStreamAcc) ThoughtBlockJustStarted() bool {
	return acc.justStartedThought
}

// ThoughtBlockJustEnded returns the full accumulated thought text when a
// thought block ended (transition: thought → text/tool-call/finish).
func (acc *GeminiStreamAcc) ThoughtBlockJustEnded() (string, bool) {
	if !acc.justEndedThought {
		return "", false
	}
	return acc.endedThoughtText, true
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

func (acc *GeminiStreamAcc) TerminalError() string {
	return acc.terminalError
}

func (acc *GeminiStreamAcc) FinishReason() string {
	return acc.finishReason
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
