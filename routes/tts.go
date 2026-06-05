package routes

import (
	"context"
	"database/sql"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"bttb/models"

	"github.com/gin-gonic/gin"
	openai "github.com/openai/openai-go/v3"
)

type ttsRequest struct {
	Text           string   `json:"text"`
	Voice          string   `json:"voice"`
	ProviderName   string   `json:"provider_name"`
	AgentID        string   `json:"agent_id"`
	ConversationID string   `json:"conversation_id"`
	VibeText       *string  `json:"vibe_text"`
	Format         string   `json:"format"`
	Speed          *float64 `json:"speed"`
}

func streamTTS(c *gin.Context) {
	runTTS(c, false)
}

// streamPublicTTS handles POST /public/audio/tts/stream for guest trial LISTEN mode.
// Same JSON body as authenticated POST /audio/tts/stream; agent_id must be the demo agent.
func streamPublicTTS(c *gin.Context) {
	var req ttsRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request; 'text' is required"})
		return
	}

	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request; 'agent_id' is required for /audio/tts/stream"})
		return
	}

	if _, ok := guestIDFromContext(c); !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Guest session required"})
		return
	}

	if !models.IsDemoAgent(agentID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Agent not available for trial"})
		return
	}

	runTTSWithRequest(c, false, req)
}

// previewTTS is implemented in agent_audio.go and calls runTTS(c, true).

// runTTS handles POST /audio/tts/stream (preview=false) and POST /audio/tts/preview (preview=true).
//
// Stream: **`agent_id` is required** in the JSON body (no conversation-only lookup). Voice and vibe
// come **only** from the database (agent audio profile). Body fields `voice` and `vibe_text` are ignored.
// DB voice is resolved with AgentAudioModeSTT (STT slot), not the response/TTS realtime slot.
//
// Preview: payload wins when provided — `vibe_text` if the key is present (use trimmed value; may be
// empty), `voice` if non-empty after trim; otherwise fall back to the same DB resolution as stream.
func runTTS(c *gin.Context, isPreview bool) {
	var req ttsRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request; 'text' is required"})
		return
	}
	runTTSWithRequest(c, isPreview, req)
}

func runTTSWithRequest(c *gin.Context, isPreview bool, req ttsRequest) {
	if !isPreview && strings.TrimSpace(req.AgentID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request; 'agent_id' is required for /audio/tts/stream"})
		return
	}

	providerName := strings.TrimSpace(req.ProviderName)
	if providerName == "" {
		providerName = models.DefaultVoiceProvider
	}

	agentID, ok := resolveTTSAgentID(c, &req)
	if !ok {
		return
	}

	var voice, vibePrompt string

	if !isPreview {
		voice, vibePrompt = resolveStreamVoiceVibe(agentID, providerName, models.AgentAudioModeSTT)
	} else {
		var err error
		voice, vibePrompt, err = resolvePreviewVoiceVibe(&req, agentID, providerName, models.AgentAudioModeSTT)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
	}

	if voice == "" {
		voice = models.DefaultVoiceCode
	}

	format := strings.ToLower(req.Format)
	if format == "" {
		format = string(openai.AudioSpeechNewParamsResponseFormatWAV)
	}
	contentType := map[string]string{
		"mp3":  "audio/mpeg",
		"wav":  "audio/wav",
		"opus": "audio/ogg",
		"aac":  "audio/aac",
		"flac": "audio/flac",
		"pcm":  "audio/wave; codec=1",
	}[format]
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	instructions := strings.TrimSpace(vibePrompt)

	var speedOpt = openai.Float(1.0)
	if req.Speed != nil {
		s := *req.Speed
		if s < 0.25 {
			s = 0.25
		}
		if s > 4.0 {
			s = 4.0
		}
		speedOpt = openai.Float(s)
	}

	model := string(openai.SpeechModelTTS1)
	instrPreview := instructions
	if len(instrPreview) > 400 {
		instrPreview = instrPreview[:400] + "…"
	}
	log.Printf("[TTS] about to call OpenAI Speech: preview=%v model=%s voice=%s format=%s agent_id=%q conversation_id=%q input_len=%d instructions_len=%d instructions_preview=%q",
		isPreview, model, voice, format, agentID, strings.TrimSpace(req.ConversationID), len(req.Text), len(instructions), instrPreview)

	client := openai.NewClient()
	params := openai.AudioSpeechNewParams{
		Input:          req.Text,
		Model:          openai.SpeechModelTTS1,
		Voice:          openai.AudioSpeechNewParamsVoice(voice),
		ResponseFormat: openai.AudioSpeechNewParamsResponseFormat(format),
		StreamFormat:   openai.AudioSpeechNewParamsStreamFormatAudio,
		Speed:          speedOpt,
	}
	if instructions != "" {
		params.Instructions = openai.String(instructions)
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()

	resp, err := client.Audio.Speech.New(ctx, params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		c.JSON(resp.StatusCode, gin.H{"error": string(b)})
		return
	}

	c.Header("Content-Type", contentType)
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			_, _ = c.Writer.Write(buf[:n])
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			break
		}
	}
}

// resolveTTSAgentID returns the agent UUID from agent_id or, if empty, from conversation_id.
// On HTTP error it writes the response and returns ("", false). Caller should abort.
func resolveTTSAgentID(c *gin.Context, req *ttsRequest) (agentID string, ok bool) {
	agentID = strings.TrimSpace(req.AgentID)
	if agentID != "" {
		return agentID, true
	}
	if strings.TrimSpace(req.ConversationID) == "" {
		return "", true
	}
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return "", false
	}
	userID, uok := userIDValue.(string)
	if !uok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return "", false
	}
	conversation, err := models.GetChatConversationByID(strings.TrimSpace(req.ConversationID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return "", false
	}
	if conversation.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this conversation"})
		return "", false
	}
	return strings.TrimSpace(conversation.AgentID), true
}

// resolveStreamVoiceVibe uses only the database (agent audio profile). Ignores request body voice/vibe.
func resolveStreamVoiceVibe(agentID, providerName string, mode models.AgentAudioMode) (voice string, vibe string) {
	log.Printf("[TTS] resolveStreamVoiceVibe: agentID=%s providerName=%s mode=%s", agentID, providerName, mode)
	if agentID == "" {
		return "", ""
	}
	resolved, err := models.ResolveAgentAudioSettings(agentID, providerName, mode)
	if err != nil || resolved == nil {
		return "", ""
	}
	voice = resolved.ResolvedVoiceCode
	if resolved.VibePrompt != nil {
		vibe = *resolved.VibePrompt
	}
	return voice, vibe
}

// resolvePreviewVoiceVibe: payload first — vibe_text key present uses trimmed value (may be empty);
// voice non-empty uses catalog voice; else DB defaults.
func resolvePreviewVoiceVibe(req *ttsRequest, agentID, providerName string, mode models.AgentAudioMode) (voice string, vibe string, err error) {
	var resolved *models.ResolvedAgentAudioSettings
	if agentID != "" {
		if r, e := models.ResolveAgentAudioSettings(agentID, providerName, mode); e == nil && r != nil {
			resolved = r
		}
	}

	if req.VibeText != nil {
		vibe = strings.TrimSpace(*req.VibeText)
	} else if resolved != nil && resolved.VibePrompt != nil {
		vibe = *resolved.VibePrompt
	}

	if strings.TrimSpace(req.Voice) != "" {
		voice, err = normalizeVoiceCodeOrFallback(providerName, req.Voice)
		return voice, vibe, err
	}
	if resolved != nil {
		voice = resolved.ResolvedVoiceCode
	}
	return voice, vibe, nil
}

func normalizeVoiceCodeOrFallback(providerName, code string) (string, error) {
	log.Printf("[TTS] normalizeVoiceCodeOrFallback: providerName=%s code=%s", providerName, code)
	code = strings.TrimSpace(code)
	if code == "" {
		return "", nil
	}
	if _, err := models.GetAgentVoiceByProviderAndCode(providerName, code); err == sql.ErrNoRows {
		log.Printf("[TTS] normalizeVoiceCodeOrFallback: code=%s not found", code)
		if fallback, ferr := models.GetFallbackAgentVoice(providerName); ferr == nil {
			log.Printf("[TTS] normalizeVoiceCodeOrFallback: fallback=%s", fallback.Code)
			return fallback.Code, nil
		}
		return models.DefaultVoiceCode, nil
	} else if err != nil {
		return "", err
	}
	log.Printf("[TTS] normalizeVoiceCodeOrFallback: code=%s", code)
	return code, nil
}
