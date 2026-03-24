package services

import (
	smmodels "bttb/integrations/survey-monkey/models"
	"bttb/jobs"
	"bttb/models"
	"bttb/templates"
	"bttb/utils"
	"database/sql"
	"encoding/json"
	"log"
	"strconv"
	"strings"
)

// BuildConversationInstructions constructs system instructions for a model based on
// agent personality, compiled knowledge, recent user memories, and conversation metadata.
// audioMode selects which agent audio profile slot is used when resolving vibe/voice context
// (e.g. routes/chat.go and routes/realtime.go pass models.AgentAudioModeResponse).
func BuildConversationInstructions(userID string, conversation *models.ChatConversation, audioMode models.AgentAudioMode) (string, error) {
	// Base personality from agent if present, otherwise default
	basePersonality := templates.GeneralSystemPrompt
	if ag, err := models.GetAgentByID(conversation.AgentID); err == nil && ag != nil {
		if ag.Personality != nil && *ag.Personality != "" {
			basePersonality = *ag.Personality
		}
	}
	systemPrompt := templates.CombineRules(basePersonality, templates.FormattingRules)

	// Agent audio profile vibe (spoken style / tone) — same vibe_text as TTS; shapes assistant voice in chat.
	if resolved, err := models.ResolveAgentAudioSettings(conversation.AgentID, models.DefaultVoiceProvider, audioMode); err == nil && resolved != nil && resolved.VibePrompt != nil {
		if v := strings.TrimSpace(*resolved.VibePrompt); v != "" {
			systemPrompt = systemPrompt + "\n\n##Voice and tone\n" + v
		}
	}

	// Build user information (name, age, sex)
	userInfoLines := []string{}
	user, _ := models.GetUserById(userID)
	if user != nil {
		if user.FirstName != "" || user.LastName != "" {
			fullName := strings.TrimSpace(strings.TrimSpace(user.FirstName + " " + user.LastName))
			if fullName != "" {
				userInfoLines = append(userInfoLines, "Name: "+fullName)
			}
		}
		if user.Age != nil {
			userInfoLines = append(userInfoLines, "Age: "+strconv.Itoa(*user.Age))
		}
		if user.Sex != nil && *user.Sex != "" {
			userInfoLines = append(userInfoLines, "Sex: "+*user.Sex)
		}
	}

	// Append compiled knowledge if present; refresh asynchronously if stale
	knowledgeTTL := utils.GetEnvAsInt("AGENT_KNOWLEDGE_TTL_DAYS", 1)
	var knowledgeSections []string

	if len(userInfoLines) > 0 {
		knowledgeSections = append(knowledgeSections, "##User information:\n"+strings.Join(userInfoLines, "\n"))
	}

	ak, err := models.GetAgentKnowledge(conversation.AgentID, userID)
	hasCompiled := err == nil && ak != nil
	if hasCompiled {
		if s := strings.TrimSpace(ak.CompiledHistory); s != "" {
			knowledgeSections = append(knowledgeSections, "##Summarized history of the user:\n"+s)
		}

		if userMems, err := models.ListUserMemories(userID, &conversation.AgentID, 200, &ak.UpdatedAt, nil); err == nil && len(userMems) > 0 {
			recentMemories := make([]string, 0, len(userMems))
			for _, m := range userMems {
				if mem := strings.TrimSpace(m.Memory); mem != "" {
					recentMemories = append(recentMemories, "- "+mem)
				}
			}
			if len(recentMemories) > 0 {
				knowledgeSections = append(knowledgeSections, "##Recent memories (not yet summarized):\n"+strings.Join(recentMemories, "\n"))
			}
		}
		if !models.IsAgentKnowledgeFresh(ak, knowledgeTTL) {
			jobs.EnqueueCompileAgentKnowledge(userID, conversation.AgentID)
		}
	} else {
		// log error if relevant, but don't spam for sql.ErrNoRows
		if err != nil && err != sql.ErrNoRows {
			log.Printf("GetAgentKnowledge error: %v", err)
		}
		jobs.EnqueueCompileAgentKnowledge(userID, conversation.AgentID)

		if userMems, err := models.ListUserMemories(userID, &conversation.AgentID, 100, nil, nil); err == nil && len(userMems) > 0 {
			memStrings := make([]string, 0, len(userMems))
			for _, m := range userMems {
				memText := strings.TrimSpace(m.Memory)
				if memText != "" {
					memStrings = append(memStrings, "- "+memText)
				}
			}
			if len(memStrings) > 0 {
				knowledgeSections = append(knowledgeSections, "##User memories:\n"+strings.Join(memStrings, "\n"))
			}
		}
	}

	if len(knowledgeSections) > 0 {
		systemPrompt = systemPrompt + "\n\n" + "#This is what we know about the user in this conversation:\n" + strings.Join(knowledgeSections, "\n\n")
	}

	// Add spiritual-checkup survey data
	if surveyData, err := models.GetSurveyQuestionsAndAnswersByAlias(userID, "spiritual-checkup"); err == nil && len(surveyData) > 0 {
		surveyPrompt := "\n\n#User took the following survey and here are the user's answers:"
		for _, qa := range surveyData {
			surveyPrompt += "\nQ: " + qa.Question + "\nA: " + qa.AnswerText
		}
		systemPrompt += surveyPrompt
	}

	// Add SurveyMonkey context when this agent has an association in sm_surveys_to_agent.
	if _, err := smmodels.GetByAgentID(conversation.AgentID); err == nil {
		if user != nil {
			email := strings.TrimSpace(strings.ToLower(user.Email))
			if email != "" {
				if smContext, err := smmodels.GetSurveyResponseContextByEmail(email); err == nil && strings.TrimSpace(smContext.ContextText) != "" {
					systemPrompt += "\n\n#Latest SurveyMonkey response context:\n" + smContext.ContextText
				}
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
					workoutPrompt := "\n\n#The videos user just viewed in the workout:\n"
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
	// 	youtubeToolInstructions := `

	// You are not allowed to fetch or infer any real YouTube data.

	// You must ONLY use the internal database of videos available through the ` + tools.SearchYouTubeContentToolName + ` tool.

	// You MUST call ` + tools.SearchYouTubeContentToolName + ` tool when:
	// - The user asks about video content, tags, transcripts, summaries, YouTube IDs, recommendations, or video metadata.
	// - The user asks about topics, themes, or concepts that might have related video content
	// - The user wants video suggestions or recommendations
	// - The user asks questions that could be answered with relevant video content
	// - You want to provide additional resources beyond your text response

	// Do not hallucinate or fabricate real YouTube information.
	// Do not search real YouTube.
	// Do not guess YouTube content or IDs.

	// You have access ONLY to the sandboxed internal list.

	// When the tool ` + tools.SearchYouTubeContentToolName + ` returns relevant videos, choose one and include the following information in your final response:
	// - Video title (from the tool response)
	// - YouTube ID (ONLY from the tool response). When presenting any video, you MUST output the YouTube ID in the following exact format:
	// YouTube ID: {valid_youtube_id_from_tool_response}
	// - Brief reason why it's relevant

	// Return only one video suggestion.
	// Your response should include both your text answer AND the video suggestion together.`

	// 	systemPrompt += youtubeToolInstructions

	// Add memory tool instructions
	memoryToolInstructions := `

IMPORTANT: You have access to a memory storage tool that helps you remember important information about users across conversations.

## When to Store Memories

You MUST proactively use the store_memory tool in these situations:

### User-Level Memories (memory_type='user'):
Store global facts about the user that should persist across all conversations:
- Personal preferences (favorite foods, activities, hobbies, interests)
- Life circumstances (job, family situation, living location, relationships)
- Health information (conditions, medications, allergies, injuries, fitness goals)
- Important dates or events (birthdays, anniversaries, upcoming plans)
- Goals and aspirations (career goals, personal development, spiritual growth)
- Beliefs and values (religious views, dietary restrictions, life philosophies)
- Past experiences they share (significant life events, achievements, challenges)
- Dislikes or things to avoid
- Any factual information they state about themselves

### Conversation-Level Memories (memory_type='conversation'):
Store context specific to this current conversation or session:
- Topics being discussed in this conversation
- Decisions made during this session
- Action items or commitments for this conversation
- Temporary context that matters for this specific discussion
- Progress within this particular conversation thread

## How to Use the Memory Tool

**REACTIVE Usage** (Keep doing this):
- When user explicitly says "remember this", "save this", "note that", "don't forget"
- Immediately store what they asked you to remember

**PROACTIVE Usage** (NEW - Take initiative):
- When the user shares factual information about themselves naturally in conversation
- When they mention preferences, goals, or important personal details
- When they correct previous information or update something about themselves
- When they share experiences or stories that reveal important facts
- When they express strong likes/dislikes
- Store memories WHILE having the conversation, not just when asked

## Important Guidelines

1. **Be Natural**: Store memories seamlessly without constantly announcing "I'll remember that"
2. **Be Selective**: Don't store trivial or obvious information. Focus on meaningful, actionable facts
3. **Be Concise**: Keep memories short and factual. Examples:
   - Good: "Prefers morning workouts around 6 AM"
   - Bad: "The user mentioned that they really like to work out in the morning and usually does it around 6 AM because that's when they feel most energized"
4. **Choose the Right Type**:
   - Use 'user' for facts that should follow them everywhere
   - Use 'conversation' for temporary context or session-specific information
5. **Update, Don't Duplicate**: If information changes, store the new version
6. **Privacy Respect**: Store what users share, but don't probe for information they don't volunteer

## Examples of Proactive Memory Storage

User: "I've been vegetarian for 3 years now"
→ Store: memory_type='user', memory="Vegetarian for 3 years"

User: "My daughter starts college in September"
→ Store: memory_type='user', memory="Has a daughter starting college in September"

User: "I'm working on improving my prayer consistency"
→ Store: memory_type='user', memory="Goal: improve prayer consistency"

User: "I usually exercise Monday, Wednesday, Friday"
→ Store: memory_type='user', memory="Exercise schedule: Mon/Wed/Fri"

User: "For this session, I want to focus on cardio"
→ Store: memory_type='conversation', memory="Session focus: cardio"

## Your Mission

Build a comprehensive understanding of each user by proactively capturing important information they share. This allows you to provide increasingly personalized and valuable support over time. The memories you store today will help you serve them better tomorrow.

Remember: You are not just responding to users—you are building a relationship by remembering what matters to them.`

	systemPrompt += memoryToolInstructions

	return systemPrompt, nil
}
