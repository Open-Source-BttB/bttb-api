package routes

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"mime/multipart"

	"github.com/gin-gonic/gin"
	openai "github.com/openai/openai-go/v3"
)

type ssePayload struct {
	Text string `json:"text"`
}

// getFormFile opens a multipart form file for the given field name.
// Caller must Close() the returned file.
func getFormFile(c *gin.Context, field string) (io.ReadCloser, *multipart.FileHeader, error) {
	fileHeader, err := c.FormFile(field)
	if err != nil {
		return nil, nil, err
	}
	f, err := fileHeader.Open()
	if err != nil {
		return nil, nil, err
	}
	return f, fileHeader, nil
}

// inferAudioContentType returns an appropriate content type for an audio file.
func inferAudioContentType(filename string, headerCT string) string {
	if headerCT != "" {
		return headerCT
	}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/m4a"
	case ".mp4":
		return "audio/mp4"
	case ".mpeg", ".mpga":
		return "audio/mpeg"
	case ".ogg":
		return "audio/ogg"
	case ".webm":
		return "audio/webm"
	case ".flac":
		return "audio/flac"
	default:
		return headerCT
	}
}

// buildTranscriptionParams constructs the OpenAI transcription params with file metadata.
func buildTranscriptionParams(model string, f io.Reader, fh *multipart.FileHeader) openai.AudioTranscriptionNewParams {
	ct := inferAudioContentType(fh.Filename, fh.Header.Get("Content-Type"))
	return openai.AudioTranscriptionNewParams{
		Model: openai.AudioModel(model),
		File:  openai.File(f, fh.Filename, ct),
	}
}

// transcribeAudio accepts an audio file and returns the full transcript as JSON (non-streaming).
func transcribeAudio(c *gin.Context) {
	f, fileHeader, err := getFormFile(c, "file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing or invalid file field"})
		return
	}
	defer f.Close()

	client := openai.NewClient()

	params := buildTranscriptionParams(string(openai.AudioModelWhisper1), f, fileHeader)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()

	result, err := client.Audio.Transcriptions.New(ctx, params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"text": strings.TrimSpace(result.Text)})
}

// streamAudioTranscription accepts an audio file and streams back a transcript via SSE (emulated streaming).
func streamAudioTranscription(c *gin.Context) {
	// Enforce SSE headers
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // for nginx proxies

	if _, ok := c.Writer.(http.Flusher); !ok {
		c.Status(http.StatusInternalServerError)
		return
	}

	// Parse multipart form (Gin handles buffering)
	f, fileHeader, err := getFormFile(c, "audio")
	if err != nil {
		WriteSSE(c, "error", map[string]string{"error": "missing or invalid file field"})
		return
	}
	defer f.Close()

	// Announce start
	WriteSSE(c, "started", map[string]string{"status": "processing"})

	// Create OpenAI client (reads OPENAI_API_KEY from env)
	client := openai.NewClient()

	// Optional model override; default to GPT-4o mini transcribe for streaming
	model := c.PostForm("model")
	if model == "" {
		model = openai.AudioModelGPT4oMiniTranscribe
	}

	// Build params
	params := buildTranscriptionParams(model, f, fileHeader)

	// Context with timeout to avoid hanging connections
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()

	// Start streaming transcription
	stream := client.Audio.Transcriptions.NewStreaming(ctx, params)
	defer stream.Close()

	for stream.Next() {
		ev := stream.Current()
		switch v := ev.AsAny().(type) {
		case openai.TranscriptionTextDeltaEvent:
			if strings.TrimSpace(v.Delta) != "" {
				WriteSSE(c, "delta", ssePayload{Text: v.Delta})
			}
		case openai.TranscriptionTextDoneEvent:
			WriteSSE(c, "done", map[string]string{"text": strings.TrimSpace(v.Text)})
		default:
			// Unknown event type; ignore
		}
	}

	if err := stream.Err(); err != nil {
		WriteSSE(c, "error", map[string]string{"error": err.Error()})
		return
	}
}
