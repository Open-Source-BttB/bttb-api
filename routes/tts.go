package routes

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	openai "github.com/openai/openai-go/v3"
)

type ttsRequest struct {
	Text           string   `json:"text"`
	Voice          string   `json:"voice"`
	Format         string   `json:"format"`
	Speed          *float64 `json:"speed"`
	Accent         string   `json:"accent"`
	EmotionalRange string   `json:"emotional_range"`
	Intonation     string   `json:"intonation"`
	Impressions    string   `json:"impressions"`
	Tone           string   `json:"tone"`
	Whispering     *bool    `json:"whispering"`
}

func streamTTS(c *gin.Context) {
	var req ttsRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request; 'text' is required"})
		return
	}

	voice := req.Voice
	if voice == "" {
		// nova', 'shimmer', 'echo', 'onyx', 'fable', 'alloy', 'ash', 'sage' or 'coral'\
		// voice = string(openai.AudioSpeechNewParamsVoiceAlloy)
		// voice = string(openai.AudioSpeechNewParamsVoiceShimmer)
		// voice = string(openai.AudioSpeechNewParamsVoiceEcho)
		voice = string(openai.AudioSpeechNewParamsVoiceAsh)
		// voice = string(openai.AudioSpeechNewParamsVoiceSage)
		// voice = string(openai.AudioSpeechNewParamsVoiceCoral)
	}

	format := strings.ToLower(req.Format)
	if format == "" {
		format = string(openai.AudioSpeechNewParamsResponseFormatWAV)
		// format = string(openai.AudioSpeechNewParamsResponseFormatPCM)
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

	// Build optional instructions from style fields
	instructions := buildTTSInstructions(&req)

	// Clamp speed to [0.25, 4.0]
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

	client := openai.NewClient()
	params := openai.AudioSpeechNewParams{
		Input: req.Text,
		// Model:          openai.SpeechModelGPT4oMiniTTS,
		Model:          openai.SpeechModelTTS1,
		Voice:          openai.AudioSpeechNewParamsVoice(voice),
		ResponseFormat: openai.AudioSpeechNewParamsResponseFormat(format),
		StreamFormat:   openai.AudioSpeechNewParamsStreamFormatAudio,
		Speed:          speedOpt,
	}
	if strings.TrimSpace(instructions) != "" {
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

	// Streaming response headers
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

func buildTTSInstructions(req *ttsRequest) string {
	parts := []string{}
	if strings.TrimSpace(req.Accent) != "" {
		parts = append(parts, "Accent: "+req.Accent)
	}
	if strings.TrimSpace(req.EmotionalRange) != "" {
		parts = append(parts, "Emotional range: "+req.EmotionalRange)
	}
	if strings.TrimSpace(req.Intonation) != "" {
		parts = append(parts, "Intonation: "+req.Intonation)
	}
	if strings.TrimSpace(req.Impressions) != "" {
		parts = append(parts, "Impressions: "+req.Impressions)
	}
	if strings.TrimSpace(req.Tone) != "" {
		parts = append(parts, "Tone: "+req.Tone)
	}
	if req.Whispering != nil && *req.Whispering {
		parts = append(parts, "Whispering: enabled")
	}
	return strings.Join(parts, "; ")
}
