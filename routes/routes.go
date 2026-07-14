package routes

import (
	emailreportevents "bttb/integrations/email-reports/events"
	emailreporthandlers "bttb/integrations/email-reports/handlers"
	emailreporttracking "bttb/integrations/email-reports/tracking"
	"bttb/integrations/survey-monkey/handlers"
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
	server.GET("/p/o/:token", emailreporttracking.OpenPixelHandler)
	server.GET("/p/c/:token/:linkId", emailreporttracking.ClickRedirectHandler)
	server.POST("/integrations/aws-ses/events", emailreportevents.SNSWebhookHandler)

	// Health check
	server.GET("/health", checkHealth)

	// Anonymous guest trial chat
	registerPublicChatRoutes(server)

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
	authenticated.POST("/related-video/progress", upsertRelatedVideoProgress)

	// YouTube content (search - used by AI tools)
	authenticated.POST("/youtube/content/search", searchYouTubeContent)

	// Audio services
	authenticated.POST("/audio/transcriptions/stream", streamAudioTranscription)
	authenticated.POST("/audio/transcriptions", transcribeAudio)
	authenticated.POST("/audio/tts/stream", streamTTS)
	authenticated.POST("/audio/tts/preview", previewTTS)
	authenticated.POST("/audio/realtime/session", createRealtimeSession)
	authenticated.GET("/audio/transcription/ws", streamSpeechToTextWS) // Chirp 3 WebSocket streaming
	authenticated.GET("/agent-voices", listAgentVoices)
	authenticated.GET("/audio/voices/:code/sample", getAgentVoiceSample)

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

	// User listing (confirmed only by default; ?include_unconfirmed=true for all)
	admin.GET("/users", listUsers)
	registerGuestSessionsAdminRoutes(admin)
	admin.GET("/agent-vibes", listAgentVibes)
	admin.POST("/agent-vibes", createAgentVibe)
	admin.GET("/agent-vibes/:id", getAgentVibe)
	admin.PATCH("/agent-vibes/:id", updateAgentVibe)
	admin.DELETE("/agent-vibes/:id", deleteAgentVibe)
	admin.GET("/agents/:id/audio-profile", getAgentAudioProfile)
	admin.PUT("/agents/:id/audio-profile", upsertAgentAudioProfile)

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
	authenticatedWithRole.PUT("/agents/:id", putAgent)
	authenticatedWithRole.PATCH("/agents/:id", patchAgent)
	authenticatedWithRole.DELETE("/agents/:id", deleteAgent)

	superAdmin := authenticatedWithRole.Group("/")
	superAdmin.Use(middlewares.RequireRole(models.RoleSuperAdmin))

	// Emails admin
	superAdmin.GET("/emails", listEmails)
	superAdmin.GET("/emails/:id", getEmail)
	superAdmin.POST("/emails", createEmail)
	superAdmin.POST("/emails/:id/duplicate", duplicateEmail)
	superAdmin.PATCH("/emails/:id", patchEmail)
	superAdmin.DELETE("/emails/:id", deleteEmail)
	superAdmin.POST("/emails/:id/send-test", sendEmailTest)
	superAdmin.POST("/emails/:id/send-now", sendEmailNow)
	superAdmin.POST("/emails/preview", previewEmail)
	superAdmin.POST("/emails/images", uploadEmailImage)
	superAdmin.GET("/emails/:id/report", emailreporthandlers.GetCampaignReport)
	superAdmin.GET("/emails/:id/report/runs", emailreporthandlers.ListRunReports)
	superAdmin.GET("/emails/:id/report/recipients", emailreporthandlers.ListRecipientStats)
	superAdmin.GET("/emails/:id/report/links", emailreporthandlers.ListLinkStats)
	superAdmin.GET("/emails/:id/report/recipients/:sendId/links", emailreporthandlers.ListRecipientLinkStats)
	superAdmin.GET("/emails/:id/report.csv", emailreporthandlers.DownloadRecipientCSV)

	// Email recipient lists (reusable audiences)
	superAdmin.GET("/email-lists", listEmailLists)
	superAdmin.POST("/email-lists", createEmailList)
	superAdmin.GET("/email-lists/:id", getEmailList)
	superAdmin.PATCH("/email-lists/:id", patchEmailList)
	superAdmin.DELETE("/email-lists/:id", deleteEmailList)
	superAdmin.GET("/email-lists/:id/addresses", listEmailListAddresses)
	superAdmin.POST("/email-lists/:id/addresses", addEmailListAddresses)
	superAdmin.DELETE("/email-lists/:id/addresses/:address", removeEmailListAddress)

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
