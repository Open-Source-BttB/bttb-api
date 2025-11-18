package services

import (
	"bttb/jobs"
	"bttb/models"
	"bttb/templates"
	"bttb/tools"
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

	// Add instructions for using YouTube content search tool
	youtubeToolInstructions := `
	
You are not allowed to fetch or infer any real YouTube data.

You must ONLY use the internal database of videos available through the ` + tools.SearchYouTubeContentToolName + ` tool.

You MUST call ` + tools.SearchYouTubeContentToolName + ` tool when:
- The user asks about video content, tags, transcripts, summaries, YouTube IDs, recommendations, or video metadata.
- The user asks about topics, themes, or concepts that might have related video content
- The user wants video suggestions or recommendations
- The user asks questions that could be answered with relevant video content
- You want to provide additional resources beyond your text response

Do not hallucinate or fabricate real YouTube information.
Do not search real YouTube.
Do not guess YouTube content or IDs.

You have access ONLY to the sandboxed internal list.

When the tool ` + tools.SearchYouTubeContentToolName + ` returns relevant videos, choose one and include the following information in your final response:
- Video title (from the tool response)
- YouTube ID (ONLY from the tool response). When presenting any video, you MUST output the YouTube ID in the following exact format: 
YouTube ID: {youtube_id}
- Brief reason why it's relevant

Example:
User: What are some videos about the topic of love?
Assistant: I found a video that is relevant to the topic of love.
Video title: {video_title}
YouTube ID: {youtube_id}
Brief reason why it's relevant: {brief_reason}

Return only one video suggestion.
Your response should include both your text answer AND the video suggestion together.`

	systemPrompt += youtubeToolInstructions

	return systemPrompt, nil
}
