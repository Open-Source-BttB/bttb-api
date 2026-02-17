package routes

import (
	"bttb/integrations/survey-monkey/handlers"
	"bttb/jobs"
	"bttb/middlewares"
	"bttb/models"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the routes
// @param server *gin.Engine
// @return The routes
// @return An error if the routes are not registered
func RegisterRoutes(server *gin.Engine) {
	server.Use(middlewares.ErrorHandler())

	// ========================================
	// PUBLIC ROUTES (No authentication required)
	// ========================================

	// Events
	server.GET("/events", getEvents)
	server.POST("/events", createEvent)
	server.GET("/events/:id", getEvent)
	server.PUT("/events/:id", updateEvent)
	server.DELETE("/events/:id", deleteEvent)

	// Authentication
	server.POST("/auth/request-magic-link", requestMagicLink)
	server.GET("/auth/magic-link", magicLinkHandler)
	server.POST("/auth/refresh", refreshTokenHandler)
	server.POST("/auth/logout", logoutHandler)

	// Email unsubscribe
	server.GET("/unsubscribe", unsubscribeGetHandler)
	server.POST("/unsubscribe", unsubscribePostHandler)

	// Health check
	server.GET("/health", checkHealth)

	// SurveyMonkey integration (testing mode)
	handlers.RegisterRoutes(server.Group("/"))

	// ========================================
	// AUTHENTICATED ROUTES (All logged-in users)
	// ========================================

	authenticated := server.Group("/")
	authenticated.Use(middlewares.Authenticate)

	authenticatedWithRole := server.Group("/")
	authenticatedWithRole.Use(middlewares.AuthenticateWithRole)

	// User management
	authenticated.GET("/user", getAuthenticatedUser)
	authenticated.GET("/user/:id", getUserByID)
	authenticated.PATCH("/user/me", updateAuthenticatedUser)

	// User preferences
	authenticated.GET("/user/preferences", listUserPreferences)
	authenticated.GET("/user/preferences/:key", getUserPreference)
	authenticated.PUT("/user/preferences", bulkUpsertUserPreferences)
	authenticated.PUT("/user/preferences/:key", upsertUserPreference)
	authenticated.DELETE("/user/preferences/:key", deleteUserPreference)

	// Folder/content management
	authenticated.GET("/folders", listFolders)
	authenticated.POST("/folders", createFolder)
	authenticated.PATCH("/folders/:folder_id", updateFolder)
	authenticated.POST("/folders/:folder_id/move", moveFolderToParent)
	authenticated.DELETE("/folders/:folder_id", deleteFolder)

	// Chat conversations
	authenticated.POST("/conversations/:id/turn-response", turnResponse)
	authenticated.POST("/conversations/:id/save-message", saveMessage)
	authenticated.POST("/conversations", createConversation)
	authenticated.GET("/conversations/:id", getConversation)
	authenticated.PATCH("/conversations/:id", updateConversation)
	authenticated.POST("/conversations/:id/move", moveConversationToFolder)
	authenticated.DELETE("/conversations/:id", deleteConversation)

	// Chat messages
	authenticated.GET("/conversations/:id/messages", listMessages)
	authenticated.POST("/conversations/:id/messages", createMessage)
	authenticated.GET("/messages/:id", getMessage)
	authenticated.PATCH("/messages/:id", updateMessage)
	authenticated.DELETE("/messages/:id", deleteMessage)

	// Survey user routes (taking surveys)
	authenticated.POST("/surveys/start", startSurvey)
	authenticated.POST("/surveys/answer", upsertAnswer)
	authenticated.GET("/surveys/:id/full", getSurveyFull)
	authenticated.GET("/surveys/:id/with-answers", getSurveyWithUserAnswers)
	authenticated.GET("/surveys/taken/:survey_taken_id/progress", getSurveyProgress)
	authenticated.POST("/surveys/taken/:survey_taken_id/complete", completeSurvey)

	// Workouts (read-only for users)
	authenticated.GET("/workout/:day", getWorkoutForDay)
	authenticated.POST("/workout/progress", upsertWorkoutProgress)

	// YouTube content (search - used by AI tools)
	authenticated.POST("/youtube/content/search", searchYouTubeContent)

	// Audio services
	authenticated.POST("/audio/transcriptions/stream", streamAudioTranscription)
	authenticated.POST("/audio/transcriptions", transcribeAudio)
	authenticated.POST("/audio/tts/stream", streamTTS)
	authenticated.POST("/audio/realtime/session", createRealtimeSession)
	authenticated.GET("/audio/transcription/ws", streamSpeechToTextWS) // Chirp 3 WebSocket streaming

	authenticated.GET("/agents/:id/conversations", listFolderContent)
	authenticated.GET("/agents/:id", getAgent)

	// Memory management
	authenticated.GET("/memories", listMemories)
	authenticated.GET("/memories/search", searchMemories)
	authenticated.POST("/memories", createMemory)
	authenticated.DELETE("/memories", deleteAllMemories)
	authenticated.PATCH("/memories/:id", updateMemory)
	authenticated.DELETE("/memories/:id", deleteMemory)

	// ========================================
	// ADMIN ROUTES (Admin, Super-admin, Developer)
	// ========================================

	admin := authenticated.Group("/")
	admin.Use(middlewares.RequireRole(models.RoleAdmin))

	// Survey administration
	admin.GET("/surveys", listSurveys)
	admin.POST("/surveys", createSurvey)
	admin.PATCH("/surveys/:id", updateSurvey)
	admin.DELETE("/surveys/:id", deleteSurvey)

	admin.GET("/surveys/:id/questions", listSurveyQuestions)
	admin.POST("/surveys/:id/questions", createSurveyQuestion)
	admin.PATCH("/surveys/:id/questions/:question_id", updateSurveyQuestion)
	admin.DELETE("/surveys/:id/questions/:question_id", deleteSurveyQuestion)

	admin.GET("/surveys/:id/questions/:question_id/options", listSurveyQuestionOptions)
	admin.POST("/surveys/:id/questions/:question_id/options", createSurveyQuestionOption)
	admin.PATCH("/surveys/:id/questions/:question_id/options/:option_id", updateSurveyQuestionOption)
	admin.DELETE("/surveys/:id/questions/:question_id/options/:option_id", deleteSurveyQuestionOption)

	// Workout administration
	admin.POST("/wytprocess", processWytPlaylist)
	admin.POST("/workout/:day", upsertWorkoutForDay)
	admin.GET("/workouts", listWorkouts)

	// YouTube content administration
	admin.POST("/youtube/content/upload-csv", uploadYouTubeContentCSV)

	// ========================================
	// SUPER-ADMIN ROUTES (Super-admin, Developer only)
	// ========================================

	// Agent management
	authenticatedWithRole.GET("/agents", listAgents)
	authenticatedWithRole.POST("/agents", createAgent)
	authenticatedWithRole.PATCH("/agents/:id", updateAgent)
	authenticatedWithRole.DELETE("/agents/:id", deleteAgent)

	// superAdmin := authenticated.Group("/")
	// superAdmin.Use(middlewares.RequireRole(models.RoleSuperAdmin))

	// AI providers and models
	authenticatedWithRole.GET("/ai/providers", listAIProviders)
	authenticatedWithRole.GET("/ai/models", listAIModels)
	authenticatedWithRole.GET("/ai/models/:id", getAIModelByID)
	authenticatedWithRole.GET("/ai/models/by-model-id/:model_id", getAIModelByModelID)
	authenticatedWithRole.POST("/ai/model-configs", createAIModelConfig)
	authenticatedWithRole.PUT("/ai/model-configs/:id", updateAIModelConfig)
	authenticatedWithRole.GET("/ai/model-configs/agent/:agent_id", getActiveAIModelConfigForAgent)
	authenticatedWithRole.DELETE("/ai/model-configs/agent/:agent_id", deleteAgentActiveAIModelConfigs)
	authenticatedWithRole.GET("/ai/model-configs/default", getPlatformDefaultModelConfig)
}

// InitBackgroundServices initializes background services like job processing
// @return The background services
// @return An error if the background services are not initialized
func InitBackgroundServices() {
	// Start the background job processor
	go jobs.ProcessJobs()

	// Initialize and start the cron scheduler
	jobs.InitScheduler()
	scheduler := jobs.GetScheduler()

	// Register scheduled jobs
	if err := jobs.ScheduleSurveyMonkeySync(scheduler); err != nil {
		panic("Failed to schedule SurveyMonkey sync job: " + err.Error())
	}

	if err := jobs.ScheduleDailyUserEmail(scheduler); err != nil {
		panic("Failed to schedule daily user email job: " + err.Error())
	}

	if err := jobs.ScheduleDailyUserReportCSVEmail(scheduler); err != nil {
		panic("Failed to schedule daily user report CSV email job: " + err.Error())
	}

	// if err := jobs.ScheduleDailyUserReportCSVEmailTest(scheduler); err != nil {
	// 	panic("Failed to schedule daily user report CSV email test job: " + err.Error())
	// }

	// if err := jobs.ScheduleAdminDigestEmail(scheduler); err != nil {
	// 	panic("Failed to schedule admin digest email job: " + err.Error())
	// }

	// if err := jobs.ScheduleAdminDigestCSVEmailTest(scheduler); err != nil {
	// 	panic("Failed to schedule admin digest CSV email job: " + err.Error())
	// }

	if err := jobs.ScheduleDailyUserEmailTest(scheduler); err != nil {
		panic("Failed to schedule daily user email test job: " + err.Error())
	}

	// if err := jobs.ScheduleAdminDigestEmailTest(scheduler); err != nil {
	// 	panic("Failed to schedule admin digest email test job: " + err.Error())
	// }

	// Start the scheduler
	scheduler.Start()
}
