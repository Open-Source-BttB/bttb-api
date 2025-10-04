package main

import (
	"log"

	"bttb-ai/db"
	"bttb-ai/routes"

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

	routes.RegisterRoutes(server)

	server.Run(":8001")
}
