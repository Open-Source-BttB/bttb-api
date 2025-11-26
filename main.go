package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"bttb/db"
	"bttb/jobs"
	"bttb/routes"
	"bttb/utils"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	db.InitDB()

	// Initialize background services (email processing, etc.)
	routes.InitBackgroundServices()

	server := gin.Default()

	config := cors.DefaultConfig()
	config.AllowOrigins = []string{
		"https://w3.bttb.ai",
		"https://www.bttb.ai",
		"https://bttb.ai",
		"http://localhost:3000",
	}
	config.AllowAllOrigins = false
	config.AllowCredentials = true
	config.AllowHeaders = []string{
		"Content-Type",
		"Authorization",
	}
	config.AllowMethods = []string{
		"GET",
		"POST",
		"PUT",
		"PATCH",
		"DELETE",
		"OPTIONS",
	}
	server.Use(cors.New(config))

	routes.RegisterRoutes(server)

	// Start the HTTP server in a goroutine to allow the main goroutine
	// to continue and listen for OS signals (like SIGINT/SIGTERM) for graceful shutdown.
	// If you started the server directly (server.Run(...)), it would block,
	// and your code below (like signal waiting and shutdown logic) would never execute
	// until the server stopped. Using a goroutine allows you to perform background tasks
	// and handle interrupts while the server is running.
	go func() {
		port := utils.GetEnv("APP_PORT", ":8000")
		log.Printf("Starting server on %s", port)
		if err := server.Run(port); err != nil {
			log.Printf("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shutdown the server
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	// Stop the cron scheduler gracefully
	if scheduler := jobs.GetScheduler(); scheduler != nil {
		scheduler.Stop()
	}

	log.Println("Server exited")
}
