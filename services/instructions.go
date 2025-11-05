package services

import (
	"bttb/jobs"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
	"database/sql"
	"encoding/json"
	"log"
)

// BuildConversationInstructions constructs system instructions for a model based on
// agent personality, compiled knowledge, recent user memories, and conversation metadata.
// The logic mirrors what is used in routes/chat.go so it can be reused across routes.
func BuildConversationInstructions(userID string, conversation *models.ChatConversation) (string, error) {
	// Base personality from agent if present, otherwise default
	basePersonality := templates.GeneralSystemPrompt
	if ag, err := models.GetAgentByID(conversation.AgentID); err == nil && ag != nil && ag.Personality != nil && *ag.Personality != "" {
		basePersonality = *ag.Personality
	}
	systemPrompt := templates.CombineRules(basePersonality, templates.FormattingRules)

	// Append compiled knowledge if present; refresh asynchronously if stale
	knowledgeTTL := utils.GetEnvAsInt("AGENT_KNOWLEDGE_TTL_DAYS", 1)
	if ak, err := models.GetAgentKnowledge(conversation.AgentID, userID); err == nil && ak != nil {
		systemPrompt = systemPrompt + "\n\n" + "Compiled knowledge:\n" + ak.CompiledHistory
		if !models.IsAgentKnowledgeFresh(ak, knowledgeTTL) {
			jobs.EnqueueCompileAgentKnowledge(userID, conversation.AgentID)
		}
	} else {
		// If no compiled knowledge yet, enqueue a job to build it
		if err != nil && err != sql.ErrNoRows {
			log.Printf("GetAgentKnowledge error: %v", err)
		}
		jobs.EnqueueCompileAgentKnowledge(userID, conversation.AgentID)

		memoriesPrompt := ""
		if userMems, err := models.ListUserMemories(userID, 20, conversation.AgentID); err == nil && userMems != nil && len(userMems) > 0 {
			for _, m := range userMems {
				if m.Memory != "" {
					memoriesPrompt = memoriesPrompt + "\n- " + m.Memory
				}
			}
			if memoriesPrompt != "" {
				systemPrompt = systemPrompt + "\n\n" + "User memories:\n" + memoriesPrompt
			}
		}
	}

	// Add workout context from conversation metadata
	if len(conversation.Metadata) > 0 {
		var meta struct {
			Workout struct {
				ID                 string   `json:"id"`
				SelectedYouTubeIDs []string `json:"selectedYoutubeIds"`
			} `json:"workout"`
		}
		if err := json.Unmarshal(conversation.Metadata, &meta); err == nil {
			if len(meta.Workout.SelectedYouTubeIDs) > 0 {
				if videos, err := models.ListWytVideosByYouTubeIDs(meta.Workout.SelectedYouTubeIDs); err == nil && len(videos) > 0 {
					workoutPrompt := "\n\nRecently selected and viewed workout videos:\n"
					for _, v := range videos {
						workoutPrompt += "- [" + v.YtID + "] " + v.Title
						if v.Description != "" {
							workoutPrompt += ": " + v.Description
						}
						workoutPrompt += "\n"
					}
					systemPrompt += workoutPrompt
				}
			}
		}
	}

	return systemPrompt, nil
}
