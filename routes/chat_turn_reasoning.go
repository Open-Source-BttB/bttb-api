package routes

import (
	"database/sql"
	"log"
	"strings"
	"sync"

	"bttb/ai/core"
	"bttb/ai/core/agent"
	"bttb/models"
)

// chatReasoningPersist buffers reasoning_summary_part.done text until the assistant chat_message
// row exists, then upserts into chat_message_reasonings. See turnResponse for context.
type chatReasoningPersist struct {
	userID         string
	conversationID string
	beforeAssistID int64

	mu sync.Mutex
	// latestAssistantID is set once we know the current assistant message id for this turn.
	latestAssistantID int64
	reasoningSummary  strings.Builder
	summaryForMsgID   int64
	pendingParts      []string
}

func newChatReasoningPersist(userID, conversationID string) *chatReasoningPersist {
	p := &chatReasoningPersist{
		userID:         userID,
		conversationID: conversationID,
	}
	beforeAssistID, err := models.GetLatestAssistantChatMessageID(conversationID)
	if err != nil && err != sql.ErrNoRows {
		log.Printf("GetLatestAssistantChatMessageID: %v", err)
	}
	if err != nil {
		p.beforeAssistID = 0
	} else {
		p.beforeAssistID = beforeAssistID
	}
	return p
}

func (p *chatReasoningPersist) aggChannel(res *agent.StreamRunnerResults) <-chan agent.AgentRunAggregator {
	if p == nil {
		return nil
	}
	return res.AggChan
}

// onAggSnapshot runs after an agent aggregator snapshot; resolves assistant id and flushes pending reasoning.
// The agent emits many snapshots per turn (initial, after each model round, after tools). Once we already know
// this request's assistant row (latestAssistantID > beforeAssistID) and nothing is waiting for an agg-time
// flush, skip GetLatestAssistantChatMessageID to avoid redundant DB reads.
func (p *chatReasoningPersist) onAggSnapshot() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if len(p.pendingParts) == 0 && p.latestAssistantID > p.beforeAssistID {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	id, err := models.GetLatestAssistantChatMessageID(p.conversationID)
	if err != nil {
		if err != sql.ErrNoRows {
			log.Printf("GetLatestAssistantChatMessageID: %v", err)
		}
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id > p.beforeAssistID {
		p.latestAssistantID = id
	}
	if len(p.pendingParts) == 0 || id <= p.beforeAssistID {
		return
	}
	txt := joinReasoningParts(p.pendingParts)
	p.pendingParts = p.pendingParts[:0]
	p.reasoningSummary.Reset()
	p.summaryForMsgID = id
	p.reasoningSummary.WriteString(txt)
	if _, err := models.UpsertChatMessageReasoning(p.userID, id, txt); err != nil {
		log.Printf("reasoning persist: UpsertChatMessageReasoning: %v", err)
	}
}

// onReasoningPartDone persists a single response.reasoning_summary_part.done when applicable.
func (p *chatReasoningPersist) onReasoningPartDone(part *core.Part) {
	if p == nil || part == nil || part.Type != "response.reasoning_summary_part.done" || part.Text == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	msgID := p.latestAssistantID
	if msgID == 0 {
		p.pendingParts = append(p.pendingParts, part.Text)
		return
	}
	if msgID != p.summaryForMsgID {
		p.reasoningSummary.Reset()
		p.summaryForMsgID = msgID
	}
	if p.reasoningSummary.Len() > 0 {
		p.reasoningSummary.WriteString("\n\n")
	}
	p.reasoningSummary.WriteString(part.Text)
	if _, err := models.UpsertChatMessageReasoning(p.userID, msgID, p.reasoningSummary.String()); err != nil {
		log.Printf("reasoning persist: UpsertChatMessageReasoning: %v", err)
	}
}

// flushFinal runs after the stream loop: agent may have dropped agg snapshots, but the assistant row exists.
func (p *chatReasoningPersist) flushFinal() {
	if p == nil || len(p.pendingParts) == 0 {
		return
	}
	id, err := models.GetLatestAssistantChatMessageID(p.conversationID)
	if err != nil {
		if err != sql.ErrNoRows {
			log.Printf("reasoning persist (final): GetLatestAssistantChatMessageID: %v", err)
		}
		return
	}
	if id <= p.beforeAssistID {
		return
	}
	txt := joinReasoningParts(p.pendingParts)
	if _, err := models.UpsertChatMessageReasoning(p.userID, id, txt); err != nil {
		log.Printf("reasoning persist (final): UpsertChatMessageReasoning: %v", err)
	}
}

func joinReasoningParts(parts []string) string {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(p)
	}
	return b.String()
}
