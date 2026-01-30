package routes

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	"bttb/ai/clients/googlespeech"
	"bttb/utils"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"google.golang.org/grpc/status"
)

// WebSocket upgrader with reasonable defaults
var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  16384,
	WriteBufferSize: 16384,
	CheckOrigin: func(r *http.Request) bool {
		// In production, you should validate the origin
		return true
	},
}

// wsMessage represents a message sent over WebSocket
type wsMessage struct {
	Event string      `json:"event"`
	Data  interface{} `json:"data"`
}

// transcriptData represents the transcript payload
type transcriptData struct {
	Text      string  `json:"text"`
	IsFinal   bool    `json:"is_final"`
	Stability float32 `json:"stability,omitempty"`
}

// errorData represents an error payload
type errorData struct {
	Message        string `json:"message"`
	Code           string `json:"code,omitempty"`
	RawMessage     string `json:"raw_message,omitempty"`
	Model          string `json:"model,omitempty"`
	Language       string `json:"language,omitempty"`
	LastAudioBytes int64  `json:"last_audio_bytes,omitempty"`
}

// streamSpeechToTextWS handles WebSocket connections for real-time speech-to-text
// using Google Cloud Speech-to-Text V2 with a single streaming session
func streamSpeechToTextWS(c *gin.Context) {
	log.Printf("[WS] New WebSocket connection request")

	// Get project ID from environment
	projectID := utils.GetEnv("GOOGLE_CLOUD_PROJECT", "")
	if projectID == "" {
		log.Printf("[WS] GOOGLE_CLOUD_PROJECT not configured")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "GOOGLE_CLOUD_PROJECT not configured"})
		return
	}

	// Upgrade HTTP connection to WebSocket
	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("[WS] WebSocket upgrade error: %v", err)
		return
	}
	defer func() {
		// We explicitly close the WebSocket connection with a normal closure (code 1000)
		// Before closing, we send a close frame to the client with Normal Closure code.
		// This informs the browser that the server is closing the connection normally,
		// which prevents WebSocket error code 1006 ("Abnormal Closure") on the client.
		// Error 1006 usually occurs if the connection is closed without a close frame,
		// so we use WriteControl to make sure the client receives a graceful close message.
		log.Printf("[WS] Closing WebSocket connection with normal closure")
		closeMsg := websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")
		conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(time.Second))
		conn.Close()
	}()

	log.Printf("[WS] WebSocket connection established")

	// Create context with cancellation
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer func() {
		log.Printf("[WS] Cancelling context")
		cancel()
	}()

	// Create Speech client
	speechClient, err := googlespeech.NewClient(ctx, projectID)
	if err != nil {
		log.Printf("Failed to create speech client: %v", err)
		sendWSError(conn, errorData{Message: "Failed to initialize speech service"})
		return
	}
	defer speechClient.Close()

	// Get optional language from query params (default: en-US)
	language := c.Query("language")
	if language == "" {
		language = googlespeech.DefaultLanguage
	}

	// Get optional model from query params
	model := c.Query("model")
	if model == "" {
		model = googlespeech.DefaultModel
	}

	// Create streaming config
	config := &googlespeech.StreamingConfig{
		ProjectID:                 projectID,
		Region:                    googlespeech.DefaultRegion,
		Model:                     model,
		LanguageCodes:             []string{language},
		InterimResults:            true,
		EnableVoiceActivityEvents: false, // Disable to reduce premature closure
	}

	// Start single streaming session (no reconnect)
	session, err := speechClient.NewStreamingSession(ctx, config)
	if err != nil {
		log.Printf("Failed to start streaming session: %v", err)
		sendWSError(conn, errorData{Message: "Failed to start transcription session"})
		return
	}
	defer session.Close()

	// Send ready message
	sendWSMessage(conn, "ready", map[string]string{"status": "connected", "model": model})

	// Channel to signal WebSocket read loop completion
	readDone := make(chan struct{})
	var lastAudioBytes atomic.Int64

	// Goroutine to read audio from WebSocket and send to Speech API
	go func() {
		log.Printf("[WS] Audio reader goroutine started")
		defer func() {
			log.Printf("[WS] Audio reader goroutine exiting, closing readDone")
			close(readDone)
		}()

		audioChunkCount := 0
		for {
			select {
			case <-ctx.Done():
				log.Printf("[WS] Audio reader: context cancelled, exiting")
				return
			default:
				messageType, message, err := conn.ReadMessage()
				if err != nil {
					if websocket.IsCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
						log.Printf("[WS] Audio reader: WebSocket closed normally by client")
					} else {
						log.Printf("[WS] Audio reader: WebSocket read error: %v", err)
					}
					log.Printf("[WS] Audio reader: calling cancel() to stop session")
					cancel()
					return
				}

				// Only process binary messages (audio data)
				switch messageType {
				case websocket.BinaryMessage:
					audioChunkCount++
					lastAudioBytes.Store(int64(len(message)))
					if audioChunkCount%50 == 0 {
						log.Printf("[WS] Audio reader: received %d audio chunks from browser", audioChunkCount)
					}
					if err := session.SendAudio(message); err != nil {
						log.Printf("[WS] Audio reader: failed to send audio to session: %v", err)
						cancel()
						return
					}
				case websocket.TextMessage:
					// Handle control messages if needed
					var controlMsg map[string]string
					if err := json.Unmarshal(message, &controlMsg); err == nil {
						if controlMsg["action"] == "stop" {
							log.Printf("[WS] Audio reader: received stop signal from client, calling cancel()")
							cancel()
							return
						}
					}
					log.Printf("[WS] Audio reader: received text message: %s", string(message))
				}
			}
		}
	}()

	log.Printf("[WS] Starting main event loop")

	// Main loop to receive transcription events and send to WebSocket
	for {
		select {
		case <-ctx.Done():
			log.Printf("[WS] Main loop: context cancelled, exiting")
			return

		case <-readDone:
			// WebSocket connection closed
			log.Printf("[WS] Main loop: readDone signaled (WebSocket closed), exiting")
			return

		case transcript, ok := <-session.Results():
			if !ok {
				log.Printf("[WS] Main loop: results channel closed, exiting")
				return
			}

			data := transcriptData{
				Text:      transcript.Text,
				IsFinal:   transcript.IsFinal,
				Stability: transcript.Stability,
			}
			eventType := "transcript"
			if transcript.IsFinal {
				eventType = "final"
			}
			log.Printf("[WS] Main loop: sending %s event: %q", eventType, transcript.Text)
			sendWSMessage(conn, eventType, data)

		case err := <-session.Errors():
			if err != nil {
				log.Printf("[WS] Main loop: error received: %v", err)
				code := ""
				if st, ok := status.FromError(err); ok {
					code = st.Code().String()
				}
				sendWSError(conn, errorData{
					Message:        "Speech stream error",
					Code:           code,
					RawMessage:     err.Error(),
					Model:          model,
					Language:       language,
					LastAudioBytes: lastAudioBytes.Load(),
				})
			}
			return
		}
	}
}

// sendWSMessage sends a JSON message over WebSocket
func sendWSMessage(conn *websocket.Conn, event string, data interface{}) {
	msg := wsMessage{
		Event: event,
		Data:  data,
	}
	jsonData, err := json.Marshal(msg)
	if err != nil {
		log.Printf("Failed to marshal WebSocket message: %v", err)
		return
	}
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, jsonData); err != nil {
		log.Printf("Failed to write WebSocket message: %v", err)
	}
}

// sendWSError sends an error message over WebSocket
func sendWSError(conn *websocket.Conn, data errorData) {
	sendWSMessage(conn, "error", data)
}
