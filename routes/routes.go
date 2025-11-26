package routes

import (
	"bttb/jobs"
	"bttb/middlewares"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the routes
// @param server *gin.Engine
// @return The routes
// @return An error if the routes are not registered
func RegisterRoutes(server *gin.Engine) {
	server.Use(middlewares.ErrorHandler())
	server.GET("/events", getEvents)
	server.POST("/events", createEvent)
	server.GET("/events/:id", getEvent)
	server.PUT("/events/:id", updateEvent)
	server.DELETE("/events/:id", deleteEvent)

	server.POST("/auth/request-magic-link", requestMagicLink)
	server.GET("/auth/magic-link", magicLinkHandler)
	server.POST("/auth/refresh", refreshTokenHandler)
	server.POST("/auth/logout", logoutHandler)

	authenticated := server.Group("/")
	authenticated.Use(middlewares.Authenticate)

	authenticated.GET("/user", getAuthenticatedUser)
	authenticated.GET("/user/:id", getUserByID)
	authenticated.PATCH("/user/me", updateAuthenticatedUser)

	authenticated.GET("/agents", listAgents)
	authenticated.GET("/agents/:id/conversations", listFolderContent)
	authenticated.GET("/agents/:id", getAgent)
	authenticated.POST("/agents", createAgent)
	authenticated.PATCH("/agents/:id", updateAgent)
	authenticated.DELETE("/agents/:id", deleteAgent)

	// folder/content route (short form; pass agent_id via query and optional folder_id)
	authenticated.GET("/folders", listFolders)
	authenticated.POST("/folders", createFolder)
	authenticated.PATCH("/folders/:folder_id", updateFolder)
	authenticated.POST("/folders/:folder_id/move", moveFolderToParent)
	authenticated.DELETE("/folders/:folder_id", deleteFolder)

	// chat conversations
	authenticated.POST("/conversations/:id/turn-response", turnResponse)
	authenticated.POST("/conversations/:id/save-message", saveMessage)

	authenticated.POST("/conversations", createConversation)
	authenticated.GET("/conversations/:id", getConversation)
	authenticated.PATCH("/conversations/:id", updateConversation)
	authenticated.POST("/conversations/:id/move", moveConversationToFolder)
	authenticated.DELETE("/conversations/:id", deleteConversation)

	// chat messages
	authenticated.GET("/conversations/:id/messages", listMessages)
	authenticated.POST("/conversations/:id/messages", createMessage)
	authenticated.GET("/messages/:id", getMessage)
	authenticated.PATCH("/messages/:id", updateMessage)
	authenticated.DELETE("/messages/:id", deleteMessage)

	// user preferences
	authenticated.GET("/user/preferences", listUserPreferences)
	authenticated.GET("/user/preferences/:key", getUserPreference)
	authenticated.PUT("/user/preferences", bulkUpsertUserPreferences)
	authenticated.PUT("/user/preferences/:key", upsertUserPreference)
	authenticated.DELETE("/user/preferences/:key", deleteUserPreference)

	// surveys admin routes
	authenticated.GET("/surveys", listSurveys)
	authenticated.POST("/surveys", createSurvey)
	authenticated.PATCH("/surveys/:id", updateSurvey)
	authenticated.DELETE("/surveys/:id", deleteSurvey)

	authenticated.GET("/surveys/:id/questions", listSurveyQuestions)
	authenticated.POST("/surveys/:id/questions", createSurveyQuestion)
	authenticated.PATCH("/surveys/:id/questions/:question_id", updateSurveyQuestion)
	authenticated.DELETE("/surveys/:id/questions/:question_id", deleteSurveyQuestion)

	authenticated.GET("/surveys/:id/questions/:question_id/options", listSurveyQuestionOptions)
	authenticated.POST("/surveys/:id/questions/:question_id/options", createSurveyQuestionOption)
	authenticated.PATCH("/surveys/:id/questions/:question_id/options/:option_id", updateSurveyQuestionOption)
	authenticated.DELETE("/surveys/:id/questions/:question_id/options/:option_id", deleteSurveyQuestionOption)

	// surveys user routes
	authenticated.POST("/surveys/start", startSurvey)
	authenticated.POST("/surveys/answer", upsertAnswer)
	authenticated.GET("/surveys/:id/full", getSurveyFull)
	authenticated.GET("/surveys/:id/with-answers", getSurveyWithUserAnswers)
	authenticated.GET("/surveys/taken/:survey_taken_id/progress", getSurveyProgress)
	authenticated.POST("/surveys/taken/:survey_taken_id/complete", completeSurvey)

	// workouts and youtube processing
	authenticated.POST("/wytprocess", processWytPlaylist)
	authenticated.POST("/workout/:day", upsertWorkoutForDay)
	authenticated.GET("/workout/:day", getWorkoutForDay)
	authenticated.POST("/workout/progress", upsertWorkoutProgress)
	//
	// authenticated.GET("/workouts/:day", getWorkoutForDay)
	authenticated.GET("/workouts", listWorkouts)

	// YouTube channel video processing
	// authenticated.POST("/youtube/channels/:channel_id/process", processYouTubeChannelVideos)
	// authenticated.GET("/youtube/channels/search", searchYouTubeChannels)

	// YouTube content CSV upload
	authenticated.POST("/youtube/content/upload-csv", uploadYouTubeContentCSV)
	authenticated.POST("/youtube/content/search", searchYouTubeContent)

	// audio transcription (SSE emulated streaming)
	authenticated.POST("/audio/transcriptions/stream", streamAudioTranscription)
	authenticated.POST("/audio/transcriptions", transcribeAudio)
	// text-to-speech (chunked streaming)
	authenticated.POST("/audio/tts/stream", streamTTS)

	// realtime session (OpenAI Realtime API)
	authenticated.POST("/audio/realtime/session", createRealtimeSession)

	// AI providers/models
	authenticated.GET("/ai/providers", listAIProviders)
	authenticated.GET("/ai/models", listAIModels)
	authenticated.GET("/ai/models/:id", getAIModelByID)
	authenticated.GET("/ai/models/by-model-id/:model_id", getAIModelByModelID)
	authenticated.POST("/ai/model-configs", createAIModelConfig)
	authenticated.PUT("/ai/model-configs/:id", updateAIModelConfig)
	authenticated.GET("/ai/model-configs/agent/:agent_id", getActiveAIModelConfigForAgent)
	authenticated.DELETE("/ai/model-configs/agent/:agent_id", deleteAgentActiveAIModelConfigs)
	authenticated.GET("/ai/model-configs/default", getPlatformDefaultModelConfig)

	// health check
	server.GET("/health", checkHealth)

	// r.HandleFunc("/auth/request-magic-link", handlers.RequestMagicLink(dbConnection, awsConfig)).Methods("POST")
	// r.HandleFunc("/auth/magic-link", handlers.MagicLinkHandler(dbConnection)).Methods("GET")
	// r.HandleFunc("/auth/refresh", handlers.RefreshTokenHandler(dbConnection)).Methods("POST")
	// r.HandleFunc("/health", handlers.Health()).Methods("GET")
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
	if err := jobs.ScheduleDailyUserEmail(scheduler); err != nil {
		panic("Failed to schedule daily user email job: " + err.Error())
	}

	// if err := jobs.ScheduleAdminDigestEmail(scheduler); err != nil {
	// 	panic("Failed to schedule admin digest email job: " + err.Error())
	// }

	// if err := jobs.ScheduleAdminDigestCSVEmailTest(scheduler); err != nil {
	// 	panic("Failed to schedule admin digest CSV email job: " + err.Error())
	// }

	// if err := jobs.ScheduleDailyUserEmailTest(scheduler); err != nil {
	// 	panic("Failed to schedule daily user email test job: " + err.Error())
	// }

	// if err := jobs.ScheduleAdminDigestEmailTest(scheduler); err != nil {
	// 	panic("Failed to schedule admin digest email test job: " + err.Error())
	// }

	// Start the scheduler
	scheduler.Start()
}
