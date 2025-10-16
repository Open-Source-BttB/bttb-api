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
	authenticated.POST("/chat/turn-response", turnResponse)

	// server.GET("/health", health)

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
}
