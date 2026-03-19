package routes

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/realtime"

	"bttb/models"
	"bttb/services"
	"bttb/tools"
	"bttb/utils"
)

type realtimeSessionRequest struct {
	Model        string   `json:"model"`
	Voice        string   `json:"voice"`
	Instructions string   `json:"instructions"`
	InputFormat  string   `json:"input_format"`  // pcm, pcma, pcmu
	OutputFormat string   `json:"output_format"` // pcm, pcma, pcmu
	Speed        *float64 `json:"speed"`         // 0.25 - 1.5
	VADMode      string   `json:"vad_mode"`      // server_vad | semantic_vad
	//
	ConversationID string `json:"conversation_id"`
}

var realtimeToolDefs = []struct {
	Name        string
	Description string
	Fn          interface{}
	JSONSchema  string
}{
	// {
	// 	Name:        tools.CalculatorToolName,
	// 	Description: tools.CalculatorToolDescription,
	// 	Fn:          tools.Calculator,
	// 	JSONSchema:  tools.CalculatorJSONSchema,
	// },
	{
		Name:        tools.WeatherToolName,
		Description: tools.WeatherToolDescription,
		Fn:          tools.Weather,
		JSONSchema:  tools.WeatherJSONSchema,
	},
	{
		Name:        tools.MemoryToolName,
		Description: tools.MemoryToolDescription,
		Fn:          tools.StoreMemory,
		JSONSchema:  tools.MemoryJSONSchema,
	},
	{
		Name:        tools.SearchYouTubeContentToolName,
		Description: tools.SearchYouTubeContentToolDescription,
		Fn:          tools.SearchYouTubeContent,
		JSONSchema:  tools.SearchYouTubeContentJSONSchema,
	},
}

// createRealtimeSession creates a server-side Realtime session client secret
// and returns it to the UI, which can then establish a WebRTC/WebSocket
// connection with OpenAI Realtime.
func createRealtimeSession(c *gin.Context) {
	var req realtimeSessionRequest
	_ = c.ShouldBindJSON(&req)

	log.Println("REALTIME: req", req.ConversationID)
	// Optionally build instructions based on conversation context if provided
	var builtInstructions string
	if strings.TrimSpace(req.ConversationID) != "" {
		userIDValue, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
			return
		}
		userID, ok := userIDValue.(string)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
			return
		}

		conversation, err := models.GetChatConversationByID(req.ConversationID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
			return
		}
		if conversation.UserID != userID {
			c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this conversation"})
			return
		}

		instr, err := services.BuildConversationInstructions(userID, conversation)
		if err != nil {
			log.Printf("Error building conversation instructions: %v", err)
		}
		builtInstructions = instr
		log.Println("REALTIME: builtInstructions", builtInstructions)
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		// model = string(realtime.RealtimeSessionCreateRequestModelGPT4oRealtimePreview2024_12_17)
		model = utils.GetEnv("OPENAI_REALTIME_MODEL", "gpt-realtime-1.5")
	} else {
		// Guardrail: reject deprecated preview models so we don't get cut off later.
		lower := strings.ToLower(model)
		if strings.Contains(lower, "gpt-4o-realtime-preview") ||
			strings.Contains(lower, "gpt-4o-mini-realtime-preview") ||
			strings.Contains(lower, "gpt-4o-audio-preview") ||
			strings.Contains(lower, "gpt-4o-mini-audio-preview") ||
			strings.Contains(lower, "realtime-preview") ||
			strings.Contains(lower, "audio-preview") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "deprecated realtime preview model; use a GA model like 'gpt-realtime-1.5', 'gpt-realtime-mini', 'gpt-audio-1.5', or 'gpt-audio-mini'"})
			return
		}
	}

	// Default voice recommended by docs (marin/cedar). Allow override.
	voice := strings.TrimSpace(req.Voice)
	if voice == "" {
		// voice = string(realtime.RealtimeAudioConfigOutputVoiceCedar)
		voice = string(realtime.RealtimeAudioConfigOutputVoiceAsh)
	}

	// Map audio formats (default to audio/pcm 24000 for both IO)
	inputFmt := strings.ToLower(strings.TrimSpace(req.InputFormat))
	outputFmt := strings.ToLower(strings.TrimSpace(req.OutputFormat))

	var inputFormat realtime.RealtimeAudioFormatsUnionParam
	var outputFormat realtime.RealtimeAudioFormatsUnionParam

	setAudioFormat := func(fmt string) realtime.RealtimeAudioFormatsUnionParam {
		switch fmt {
		case "pcmu":
			return realtime.RealtimeAudioFormatsUnionParam{
				OfAudioPCMU: &realtime.RealtimeAudioFormatsAudioPCMUParam{Type: "audio/pcmu"},
			}
		case "pcma":
			return realtime.RealtimeAudioFormatsUnionParam{
				OfAudioPCMA: &realtime.RealtimeAudioFormatsAudioPCMAParam{Type: "audio/pcma"},
			}
		default:
			return realtime.RealtimeAudioFormatsUnionParam{
				OfAudioPCM: &realtime.RealtimeAudioFormatsAudioPCMParam{Rate: 24000, Type: "audio/pcm"},
			}
		}
	}

	inputFormat = setAudioFormat(inputFmt)
	outputFormat = setAudioFormat(outputFmt)

	// VAD configuration; default to server_vad with create_response=true
	var turnDetection realtime.RealtimeAudioInputTurnDetectionUnionParam
	vadMode := strings.ToLower(strings.TrimSpace(req.VADMode))
	if vadMode == "" {
		vadMode = "server_vad"
	}
	if vadMode == "semantic_vad" {
		turnDetection = realtime.RealtimeAudioInputTurnDetectionUnionParam{
			OfSemanticVad: &realtime.RealtimeAudioInputTurnDetectionSemanticVadParam{
				Type:              "semantic_vad",
				CreateResponse:    openai.Bool(true),
				InterruptResponse: openai.Bool(true),
				Eagerness:         "auto",
			},
		}
	} else {
		turnDetection = realtime.RealtimeAudioInputTurnDetectionUnionParam{
			OfServerVad: &realtime.RealtimeAudioInputTurnDetectionServerVadParam{
				Type:              "server_vad",
				CreateResponse:    openai.Bool(true),
				InterruptResponse: openai.Bool(true),
				SilenceDurationMs: openai.Int(500),
				PrefixPaddingMs:   openai.Int(300),
				Threshold:         openai.Float(0.5),
			},
		}
	}

	// Build session configuration
	sess := &realtime.RealtimeSessionCreateRequestParam{
		Type:  "realtime",
		Model: realtime.RealtimeSessionCreateRequestModel(model),
		Audio: realtime.RealtimeAudioConfigParam{
			Input: realtime.RealtimeAudioConfigInputParam{
				Format:        inputFormat,
				TurnDetection: turnDetection,
				NoiseReduction: realtime.RealtimeAudioConfigInputNoiseReductionParam{
					Type: realtime.NoiseReductionTypeFarField,
				},
				Transcription: realtime.AudioTranscriptionParam{
					Model: realtime.AudioTranscriptionModelGPT4oMiniTranscribe,
				},
			},
			Output: realtime.RealtimeAudioConfigOutputParam{
				Format: outputFormat,
				Voice:  realtime.RealtimeAudioConfigOutputVoice(voice),
			},
		},
		OutputModalities: []string{"audio"},
	}
	// Merge built instructions with any additional user-provided instructions
	if strings.TrimSpace(builtInstructions) != "" && strings.TrimSpace(req.Instructions) != "" {
		sess.Instructions = openai.String(builtInstructions + "\n\n" + req.Instructions)
	} else if strings.TrimSpace(builtInstructions) != "" {
		sess.Instructions = openai.String(builtInstructions)
	} else if strings.TrimSpace(req.Instructions) != "" {
		sess.Instructions = openai.String(req.Instructions)
	}
	if req.Speed != nil {
		s := *req.Speed
		if s < 0.25 {
			s = 0.25
		}
		if s > 1.5 {
			s = 1.5
		}
		sess.Audio.Output.Speed = openai.Float(s)
	}

	// Add tools to the session
	var sessionTools realtime.RealtimeToolsConfigParam
	for _, tool := range realtimeToolDefs {
		// Parse JSON schema string into object
		var parameters map[string]interface{}
		if err := json.Unmarshal([]byte(tool.JSONSchema), &parameters); err != nil {
			log.Printf("Error parsing JSON schema for tool %s: %v", tool.Name, err)
			continue
		}

		sessionTools = append(sessionTools, realtime.RealtimeToolsConfigUnionParam{
			OfFunction: &realtime.RealtimeFunctionToolParam{
				Name:        openai.String(tool.Name),
				Description: openai.String(tool.Description),
				Parameters:  parameters,
				Type:        realtime.RealtimeFunctionToolTypeFunction,
			},
		})
	}
	sess.Tools = sessionTools

	client := openai.NewClient()
	params := realtime.ClientSecretNewParams{
		Session: realtime.ClientSecretNewParamsSessionUnion{OfRealtime: sess},
		// Optional: configure client secret TTL
		// ExpiresAfter: realtime.ClientSecretNewParamsExpiresAfter{Seconds: openai.Int(600), Anchor: "created_at"},
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	res, err := client.Realtime.ClientSecrets.New(ctx, params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Return the full response (includes value, expires_at, and session config)
	c.JSON(http.StatusOK, res)
}

// func createRealtimeSession1(c *gin.Context) {
// 	var req realtimeSessionRequest
// 	if err := c.ShouldBindJSON(&req); err != nil {
// 		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
// 		return
// 	}

// 	// Optionally build instructions based on conversation context and merge with req.Instructions
// 	var builtInstructions string
// 	// if strings.TrimSpace(req.ConversationID) != "" {
// 	// 	userIDValue, exists := c.Get("user_id")
// 	// 	if !exists {
// 	// 		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
// 	// 		return
// 	// 	}
// 	// 	userID, ok := userIDValue.(string)
// 	// 	if !ok {
// 	// 		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
// 	// 		return
// 	// 	}
// 	// 	if conv, err := models.GetChatConversationByID(req.ConversationID); err == nil && conv != nil && conv.UserID == userID {
// 	// 		if instr, err := services.BuildConversationInstructions(userID, conv); err == nil {
// 	// 			builtInstructions = instr
// 	// 		} else {
// 	// 			log.Printf("Error building conversation instructions: %v", err)
// 	// 		}
// 	// 	} else if err != nil {
// 	// 		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
// 	// 		return
// 	// 	} else {
// 	// 		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this conversation"})
// 	// 		return
// 	// 	}
// 	// }
// 	mergedInstructions := strings.TrimSpace(builtInstructions)
// 	if s := strings.TrimSpace(req.Instructions); s != "" {
// 		if mergedInstructions != "" {
// 			mergedInstructions = mergedInstructions + "\n\n" + s
// 		} else {
// 			mergedInstructions = s
// 		}
// 	}

// 	vadType := "semantic_vad"
// 	if strings.ToLower(strings.TrimSpace(req.VADMode)) == "server_vad" {
// 		vadType = "server_vad"
// 	}

// 	// Map input/output formats when provided (defaults handled by API: pcm16)
// 	mapFormat := func(f string) string {
// 		switch strings.ToLower(strings.TrimSpace(f)) {
// 		case "pcmu":
// 			return "g711_ulaw"
// 		case "pcma":
// 			return "g711_alaw"
// 		case "pcm":
// 			fallthrough
// 		default:
// 			return "pcm16"
// 		}
// 	}

// 	// Optional speed clamp 0.25 - 1.5
// 	var speedVal *float64
// 	if req.Speed != nil {
// 		s := *req.Speed
// 		if s < 0.25 {
// 			s = 0.25
// 		}
// 		if s > 1.5 {
// 			s = 1.5
// 		}
// 		speedVal = &s
// 	}

// 	// Get OpenAI API key from environment
// 	apiKey := utils.GetEnv("OPENAI_API_KEY", "")
// 	if apiKey == "" {
// 		c.JSON(http.StatusInternalServerError, gin.H{"error": "OpenAI API key not configured"})
// 		return
// 	}
// 	apiURL := "https://api.openai.com/v1/realtime/sessions"

// 	// Build model/voice from request with sensible defaults
// 	model := strings.TrimSpace(req.Model)
// 	if model == "" {
// 		// model = string(realtime.RealtimeSessionCreateRequestModelGPT4oRealtimePreview2024_12_17)
// 		model = string(realtime.RealtimeSessionCreateRequestModelGPTRealtime)
// 	}
// 	voice := strings.TrimSpace(req.Voice)
// 	if voice == "" {
// 		voice = string(realtime.RealtimeAudioConfigOutputVoiceAlloy)
// 	}

// 	payload := map[string]interface{}{
// 		"model": model,
// 		"voice": voice,
// 		"turn_detection": map[string]interface{}{
// 			"type":               vadType,
// 			"create_response":    false,
// 			"interrupt_response": false,
// 		},
// 		"input_audio_transcription": map[string]interface{}{
// 			"model": "whisper-1",
// 		},
// 	}
// 	if mergedInstructions != "" {
// 		payload["instructions"] = mergedInstructions
// 	}
// 	if f := strings.TrimSpace(req.InputFormat); f != "" {
// 		payload["input_audio_format"] = mapFormat(f)
// 	}
// 	if f := strings.TrimSpace(req.OutputFormat); f != "" {
// 		payload["output_audio_format"] = mapFormat(f)
// 	}
// 	if speedVal != nil {
// 		payload["speed"] = *speedVal
// 	}

// 	jsonData, err := json.Marshal(payload)
// 	if err != nil {
// 		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to marshal payload"})
// 		return
// 	}

// 	httpReq, err := http.NewRequest("POST", apiURL, strings.NewReader(string(jsonData)))
// 	if err != nil {
// 		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create request"})
// 		return
// 	}

// 	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
// 	httpReq.Header.Set("Content-Type", "application/json")

// 	client := &http.Client{Timeout: 15 * time.Second}
// 	resp, err := client.Do(httpReq)
// 	if err != nil {
// 		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to call OpenAI"})
// 		return
// 	}
// 	defer resp.Body.Close()

// 	body, err := io.ReadAll(resp.Body)
// 	if err != nil {
// 		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read response body"})
// 		return
// 	}

// 	if resp.StatusCode != http.StatusOK {
// 		log.Println("OpenAI error:", string(body))
// 		c.JSON(http.StatusInternalServerError, gin.H{"error": string(body)})
// 		return
// 	}

// 	var respObj map[string]interface{}
// 	if err := json.Unmarshal(body, &respObj); err != nil {
// 		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse response JSON"})
// 		return
// 	}

// 	c.JSON(http.StatusOK, respObj)

// }
