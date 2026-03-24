package routes

import (
	"context"
	"database/sql"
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
	ProviderName string   `json:"provider_name"`
	AgentID      string   `json:"agent_id"`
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
	agentID := strings.TrimSpace(req.AgentID)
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

		instr, err := services.BuildConversationInstructions(userID, conversation, models.AgentAudioModeResponse)
		if err != nil {
			log.Printf("Error building conversation instructions: %v", err)
		}
		builtInstructions = instr
		if strings.TrimSpace(agentID) == "" {
			agentID = strings.TrimSpace(conversation.AgentID)
		}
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

	providerName := strings.TrimSpace(req.ProviderName)
	if providerName == "" {
		providerName = models.DefaultVoiceProvider
	}

	// Resolved agent audio (response voice slot) for output voice only; vibe lives in builtInstructions from BuildConversationInstructions.
	var audioResolved *models.ResolvedAgentAudioSettings
	if agentID != "" {
		if r, err := models.ResolveAgentAudioSettings(agentID, providerName, models.AgentAudioModeResponse); err == nil && r != nil {
			audioResolved = r
		}
	}

	voice, err := realtimeOutputVoiceCode(providerName, req.Voice, audioResolved)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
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
	var instrParts []string
	if s := strings.TrimSpace(builtInstructions); s != "" {
		instrParts = append(instrParts, s)
	}
	if s := strings.TrimSpace(req.Instructions); s != "" {
		instrParts = append(instrParts, s)
	}
	if len(instrParts) > 0 {
		sess.Instructions = openai.String(strings.Join(instrParts, "\n\n"))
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

// realtimeOutputVoiceCode picks the Realtime output voice: explicit request body wins, then
// resolved agent profile (response voice slot), then default.
func realtimeOutputVoiceCode(providerName, requestedVoice string, resolved *models.ResolvedAgentAudioSettings) (string, error) {
	code := strings.TrimSpace(requestedVoice)
	if code != "" {
		if _, err := models.GetAgentVoiceByProviderAndCode(providerName, code); err == sql.ErrNoRows {
			if fallback, ferr := models.GetFallbackAgentVoice(providerName); ferr == nil {
				return fallback.Code, nil
			}
			return models.DefaultVoiceCode, nil
		} else if err != nil {
			return "", err
		}
		return code, nil
	}
	if resolved != nil && strings.TrimSpace(resolved.ResolvedVoiceCode) != "" {
		return resolved.ResolvedVoiceCode, nil
	}
	return models.DefaultVoiceCode, nil
}
