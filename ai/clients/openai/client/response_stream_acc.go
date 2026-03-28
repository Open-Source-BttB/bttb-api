package client

import (
	"strings"

	"github.com/openai/openai-go/v3/responses"
)

// ResponseStreamAcc aggregates Responses streaming events into higher-level units.
// It tracks in-progress output messages, function calls, reasoning text, and select
// built-in tool calls (web_search, image_generation, file_search) by output index.
type ResponseStreamAcc struct {
	// output_text accumulation
	textByIndex map[int64][]string
	// reasoning text accumulation
	reasoningByIndex map[int64]*strings.Builder
	// reasoning summary text accumulation
	reasoningSummaryByIndex map[int64]*strings.Builder

	// content part events queues (added/done)
	contentPartAddedQueue []struct {
		outputIndex int64
		partType    string
		text        string
		refusal     string
	}
	contentPartDoneQueue []struct {
		outputIndex int64
		partType    string
		text        string
		refusal     string
	}

	// reasoning summary part events queues (added/done)
	reasoningSummaryPartAddedQueue []struct {
		outputIndex  int64
		summaryIndex int64
		text         string
	}
	reasoningSummaryPartDoneQueue []struct {
		outputIndex  int64
		summaryIndex int64
		text         string
	}

	// output item added events queue
	outputItemAddedQueue []struct {
		outputIndex int64
		itemType    string
		itemID      string
	}

	// function_call state per output index
	funcByIndex map[int64]*struct {
		id        string
		callID    string
		name      string
		arguments strings.Builder
	}

	// web_search state per output index
	webSearchByIndex map[int64]*responses.ResponseFunctionWebSearch
	// image_generation state per output index
	imageGenByIndex map[int64]*responses.ResponseOutputItemImageGenerationCall
	// file_search state per output index
	fileSearchByIndex map[int64]*responses.ResponseFileSearchToolCall

	// completion flags
	finishedContentIndex          map[int64]bool
	finishedToolIndex             map[int64]bool
	finishedReasoningIndex        map[int64]bool
	finishedReasoningSummaryIndex map[int64]bool
	finishedWebSearchIndex        map[int64]bool
	finishedImageGenIndex         map[int64]bool
	finishedFileSearchIndex       map[int64]bool

	// terminal response status (response.incomplete, response.failed, etc.)
	responseStatus string
	responseError  string
}

func NewResponseStreamAcc() *ResponseStreamAcc {
	return &ResponseStreamAcc{
		textByIndex:             map[int64][]string{},
		reasoningByIndex:        map[int64]*strings.Builder{},
		reasoningSummaryByIndex: map[int64]*strings.Builder{},
		funcByIndex: map[int64]*struct {
			id, callID, name string
			arguments        strings.Builder
		}{},
		webSearchByIndex:              map[int64]*responses.ResponseFunctionWebSearch{},
		imageGenByIndex:               map[int64]*responses.ResponseOutputItemImageGenerationCall{},
		fileSearchByIndex:             map[int64]*responses.ResponseFileSearchToolCall{},
		finishedContentIndex:          map[int64]bool{},
		finishedToolIndex:             map[int64]bool{},
		finishedReasoningIndex:        map[int64]bool{},
		finishedReasoningSummaryIndex: map[int64]bool{},
		finishedWebSearchIndex:        map[int64]bool{},
		finishedImageGenIndex:         map[int64]bool{},
		finishedFileSearchIndex:       map[int64]bool{},
	}
}

// Add processes a single Responses stream event and updates internal state.
func (a *ResponseStreamAcc) Add(ev responses.ResponseStreamEventUnion) {
	switch ev.Type {
	case "response.content_part.added":
		added := ev.AsResponseContentPartAdded()
		a.contentPartAddedQueue = append(a.contentPartAddedQueue, struct {
			outputIndex int64
			partType    string
			text        string
			refusal     string
		}{outputIndex: added.OutputIndex, partType: added.Part.Type, text: added.Part.Text, refusal: added.Part.Refusal})
		// If the API streams a refusal, treat it as a terminal condition so the UI can
		// stop any spinners and display a user-friendly message.
		if added.Part.Refusal != "" && a.responseError == "" {
			a.responseStatus = "refused"
			a.responseError = "I can't help with that request. Try rephrasing or asking about a different topic."
		}
	case "response.content_part.done":
		done := ev.AsResponseContentPartDone()
		a.contentPartDoneQueue = append(a.contentPartDoneQueue, struct {
			outputIndex int64
			partType    string
			text        string
			refusal     string
		}{outputIndex: done.OutputIndex, partType: done.Part.Type, text: done.Part.Text, refusal: done.Part.Refusal})
		if done.Part.Refusal != "" && a.responseError == "" {
			a.responseStatus = "refused"
			a.responseError = "I can't help with that request. Try rephrasing or asking about a different topic."
		}

	case "response.reasoning_summary_part.added":
		added := ev.AsResponseReasoningSummaryPartAdded()
		a.reasoningSummaryPartAddedQueue = append(a.reasoningSummaryPartAddedQueue, struct {
			outputIndex  int64
			summaryIndex int64
			text         string
		}{outputIndex: added.OutputIndex, summaryIndex: added.SummaryIndex, text: added.Part.Text})
	case "response.reasoning_summary_part.done":
		done := ev.AsResponseReasoningSummaryPartDone()
		a.reasoningSummaryPartDoneQueue = append(a.reasoningSummaryPartDoneQueue, struct {
			outputIndex  int64
			summaryIndex int64
			text         string
		}{outputIndex: done.OutputIndex, summaryIndex: done.SummaryIndex, text: done.Part.Text})

	case "response.output_item.added":
		added := ev.AsResponseOutputItemAdded()
		// Store output item added event
		itemType := "unknown"
		itemID := ""
		switch v := added.Item.AsAny().(type) {
		case responses.ResponseOutputMessage:
			itemType = "message"
			itemID = v.ID
		case responses.ResponseFunctionToolCall:
			itemType = "function_call"
			itemID = v.ID
		case responses.ResponseReasoningItem:
			itemType = "reasoning"
			itemID = v.ID
		case responses.ResponseFunctionWebSearch:
			itemType = "web_search"
			itemID = v.ID
		case responses.ResponseOutputItemImageGenerationCall:
			itemType = "image_generation"
			itemID = v.ID
		case responses.ResponseFileSearchToolCall:
			itemType = "file_search"
			itemID = v.ID
		}
		a.outputItemAddedQueue = append(a.outputItemAddedQueue, struct {
			outputIndex int64
			itemType    string
			itemID      string
		}{outputIndex: added.OutputIndex, itemType: itemType, itemID: itemID})

		switch v := added.Item.AsAny().(type) {
		case responses.ResponseOutputMessage:
			if _, ok := a.textByIndex[added.OutputIndex]; !ok {
				a.textByIndex[added.OutputIndex] = []string{}
			}
			for _, c := range v.Content {
				if c.Type == "output_text" && c.Text != "" {
					a.textByIndex[added.OutputIndex] = append(a.textByIndex[added.OutputIndex], c.Text)
				}
			}
		case responses.ResponseFunctionToolCall:
			st := &struct {
				id        string
				callID    string
				name      string
				arguments strings.Builder
			}{id: v.ID, callID: v.CallID, name: v.Name}
			a.funcByIndex[added.OutputIndex] = st
		case responses.ResponseReasoningItem:
			if _, ok := a.reasoningByIndex[added.OutputIndex]; !ok {
				a.reasoningByIndex[added.OutputIndex] = &strings.Builder{}
			}
		case responses.ResponseFunctionWebSearch:
			// capture current snapshot
			cpy := v
			a.webSearchByIndex[added.OutputIndex] = &cpy
		case responses.ResponseOutputItemImageGenerationCall:
			cpy := v
			a.imageGenByIndex[added.OutputIndex] = &cpy
		case responses.ResponseFileSearchToolCall:
			cpy := v
			a.fileSearchByIndex[added.OutputIndex] = &cpy
		}
	case "response.output_item.done":
		done := ev.AsResponseOutputItemDone()
		switch v := done.Item.AsAny().(type) {
		case responses.ResponseOutputMessage:
			a.finishedContentIndex[done.OutputIndex] = true
		case responses.ResponseFunctionToolCall:
			if st, ok := a.funcByIndex[done.OutputIndex]; ok {
				if v.Arguments != "" && st.arguments.Len() == 0 {
					st.arguments.WriteString(v.Arguments)
				}
			}
			a.finishedToolIndex[done.OutputIndex] = true
		case responses.ResponseReasoningItem:
			a.finishedReasoningIndex[done.OutputIndex] = true
		case responses.ResponseFunctionWebSearch:
			a.finishedWebSearchIndex[done.OutputIndex] = true
		case responses.ResponseOutputItemImageGenerationCall:
			a.finishedImageGenIndex[done.OutputIndex] = true
		case responses.ResponseFileSearchToolCall:
			a.finishedFileSearchIndex[done.OutputIndex] = true
		}

	case "response.output_text.delta":
		delta := ev.AsResponseOutputTextDelta()
		if _, ok := a.textByIndex[delta.OutputIndex]; !ok {
			a.textByIndex[delta.OutputIndex] = []string{}
		}
		a.textByIndex[delta.OutputIndex] = append(a.textByIndex[delta.OutputIndex], delta.Delta)
	case "response.output_text.done":
		done := ev.AsResponseOutputTextDone()
		// mark content finished for this output index
		a.finishedContentIndex[done.OutputIndex] = true

	case "response.reasoning_text.delta":
		rd := ev.AsResponseReasoningTextDelta()
		b := a.reasoningByIndex[rd.OutputIndex]
		if b == nil {
			b = &strings.Builder{}
			a.reasoningByIndex[rd.OutputIndex] = b
		}
		b.WriteString(rd.Delta)
	case "response.reasoning_text.done":
		rd := ev.AsResponseReasoningTextDone()
		_ = rd // no payload beyond index
		a.finishedReasoningIndex[rd.OutputIndex] = true

	case "response.reasoning_summary_text.delta":
		rd := ev.AsResponseReasoningSummaryTextDelta()
		b := a.reasoningSummaryByIndex[rd.OutputIndex]
		if b == nil {
			b = &strings.Builder{}
			a.reasoningSummaryByIndex[rd.OutputIndex] = b
		}
		b.WriteString(rd.Delta)
	case "response.reasoning_summary_text.done":
		rd := ev.AsResponseReasoningSummaryTextDone()
		_ = rd // no payload beyond index
		a.finishedReasoningSummaryIndex[rd.OutputIndex] = true

	case "response.function_call_arguments.delta":
		delta := ev.AsResponseFunctionCallArgumentsDelta()
		if st, ok := a.funcByIndex[delta.OutputIndex]; ok {
			st.arguments.WriteString(delta.Delta)
		}
	case "response.function_call_arguments.done":
		fd := ev.AsResponseFunctionCallArgumentsDone()
		if st, ok := a.funcByIndex[fd.OutputIndex]; ok {
			if st.arguments.Len() == 0 {
				st.arguments.WriteString(fd.Arguments)
			}
		}

	// Explicit refusal stream events (some SDKs/models emit these rather than
	// embedding refusal content into content_part.* events).
	case "response.refusal.delta":
		// no-op (we only need the terminal signal)
	case "response.refusal.done":
		a.responseStatus = "refused"
		if a.responseError == "" {
			a.responseError = "I can't help with that request. Try rephrasing or asking about a different topic."
		}

	case "response.completed":
		a.responseStatus = "completed"
	case "response.cancelled":
		a.responseStatus = "cancelled"
		if a.responseError == "" {
			a.responseError = "The request was cancelled. Please try again."
		}
	case "response.incomplete":
		a.responseStatus = "incomplete"
		if a.responseError == "" {
			a.responseError = "The response was cut off before it could finish. Try increasing the max output tokens."
		}
	case "response.failed":
		a.responseStatus = "failed"
		if a.responseError == "" {
			a.responseError = "Something went wrong while generating the response. Please try again."
		}
	}
}

// JustFinishedContent returns the joined text for any output index whose content just finished.
func (a *ResponseStreamAcc) JustFinishedContent() (string, bool) {
	for idx, finished := range a.finishedContentIndex {
		if finished {
			delete(a.finishedContentIndex, idx)
			parts := a.textByIndex[idx]
			delete(a.textByIndex, idx)
			return strings.Join(parts, ""), true
		}
	}
	return "", false
}

// JustContentPartAdded returns the most recent content part added event, if any.
func (a *ResponseStreamAcc) JustContentPartAdded() (text string, refusal string, ok bool) {
	if len(a.contentPartAddedQueue) == 0 {
		return "", "", false
	}
	ev := a.contentPartAddedQueue[0]
	a.contentPartAddedQueue = a.contentPartAddedQueue[1:]
	return ev.text, ev.refusal, true
}

// JustOutputItemAdded returns the most recent output item added event, if any.
func (a *ResponseStreamAcc) JustOutputItemAdded() (outputIndex int64, itemType string, itemID string, ok bool) {
	if len(a.outputItemAddedQueue) == 0 {
		return 0, "", "", false
	}
	ev := a.outputItemAddedQueue[0]
	a.outputItemAddedQueue = a.outputItemAddedQueue[1:]
	return ev.outputIndex, ev.itemType, ev.itemID, true
}

// JustContentPartDone returns the most recent content part done event, if any.
func (a *ResponseStreamAcc) JustContentPartDone() (text string, refusal string, ok bool) {
	if len(a.contentPartDoneQueue) == 0 {
		return "", "", false
	}
	ev := a.contentPartDoneQueue[0]
	a.contentPartDoneQueue = a.contentPartDoneQueue[1:]
	return ev.text, ev.refusal, true
}

// JustFinishedToolCallFull returns id, callID, name, arguments for a completed function tool call.
func (a *ResponseStreamAcc) JustFinishedToolCall() (callID string, name string, arguments string, ok bool) {
	for idx, finished := range a.finishedToolIndex {
		if finished {
			delete(a.finishedToolIndex, idx)
			if st, ok2 := a.funcByIndex[idx]; ok2 {
				delete(a.funcByIndex, idx)
				return st.callID, st.name, st.arguments.String(), true
			}
		}
	}
	return "", "", "", false
}

// JustFinishedReasoning returns accumulated reasoning text, if any completed.
func (a *ResponseStreamAcc) JustFinishedReasoning() (string, bool) {
	for idx, finished := range a.finishedReasoningIndex {
		if finished {
			delete(a.finishedReasoningIndex, idx)
			var s string
			if b := a.reasoningByIndex[idx]; b != nil {
				s = b.String()
				delete(a.reasoningByIndex, idx)
			}
			return s, true
		}
	}
	return "", false
}

// JustFinishedReasoningSummary returns accumulated reasoning summary text, if any completed.
func (a *ResponseStreamAcc) JustFinishedReasoningSummary() (string, bool) {
	for idx, finished := range a.finishedReasoningSummaryIndex {
		if finished {
			delete(a.finishedReasoningSummaryIndex, idx)
			var s string
			if b := a.reasoningSummaryByIndex[idx]; b != nil {
				s = b.String()
				delete(a.reasoningSummaryByIndex, idx)
			}
			return s, true
		}
	}
	return "", false
}

// JustReasoningSummaryPartAdded returns the most recent reasoning summary part added event, if any.
func (a *ResponseStreamAcc) JustReasoningSummaryPartAdded() (text string, ok bool) {
	if len(a.reasoningSummaryPartAddedQueue) == 0 {
		return "", false
	}
	ev := a.reasoningSummaryPartAddedQueue[0]
	a.reasoningSummaryPartAddedQueue = a.reasoningSummaryPartAddedQueue[1:]
	return ev.text, true
}

// JustReasoningSummaryPartDone returns the most recent reasoning summary part done event, if any.
func (a *ResponseStreamAcc) JustReasoningSummaryPartDone() (text string, ok bool) {
	if len(a.reasoningSummaryPartDoneQueue) == 0 {
		return "", false
	}
	ev := a.reasoningSummaryPartDoneQueue[0]
	a.reasoningSummaryPartDoneQueue = a.reasoningSummaryPartDoneQueue[1:]
	return ev.text, true
}

// JustFinishedWebSearch returns the final web search item if completed.
func (a *ResponseStreamAcc) JustFinishedWebSearch() (*responses.ResponseFunctionWebSearch, bool) {
	for idx, finished := range a.finishedWebSearchIndex {
		if finished {
			delete(a.finishedWebSearchIndex, idx)
			it := a.webSearchByIndex[idx]
			delete(a.webSearchByIndex, idx)
			return it, it != nil
		}
	}
	return nil, false
}

// JustFinishedImageGeneration returns the image generation call if completed.
func (a *ResponseStreamAcc) JustFinishedImageGeneration() (*responses.ResponseOutputItemImageGenerationCall, bool) {
	for idx, finished := range a.finishedImageGenIndex {
		if finished {
			delete(a.finishedImageGenIndex, idx)
			it := a.imageGenByIndex[idx]
			delete(a.imageGenByIndex, idx)
			return it, it != nil
		}
	}
	return nil, false
}

// JustFinishedFileSearch returns the file search call if completed.
func (a *ResponseStreamAcc) JustFinishedFileSearch() (*responses.ResponseFileSearchToolCall, bool) {
	for idx, finished := range a.finishedFileSearchIndex {
		if finished {
			delete(a.finishedFileSearchIndex, idx)
			it := a.fileSearchByIndex[idx]
			delete(a.fileSearchByIndex, idx)
			return it, it != nil
		}
	}
	return nil, false
}

// TerminalError returns a non-empty error string if the response ended with a
// non-success terminal status (e.g. "incomplete" when reasoning exhausted the
// token budget, or "failed" on an API-side error).
func (a *ResponseStreamAcc) TerminalError() string {
	return a.responseError
}

// FlushRemainingContent returns any accumulated text that was never marked as
// finished via a response.output_text.done event. This handles edge cases where
// the stream ends abruptly (response.incomplete, response.failed, token
// exhaustion during reasoning) without the proper completion event.
func (a *ResponseStreamAcc) FlushRemainingContent() string {
	for idx, parts := range a.textByIndex {
		if len(parts) > 0 {
			text := strings.Join(parts, "")
			delete(a.textByIndex, idx)
			delete(a.finishedContentIndex, idx)
			if text != "" {
				return text
			}
		}
	}
	return ""
}
