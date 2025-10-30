package main

import (
	"log"

	"bttb/db"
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
	// config.AllowOrigins = []string{
	// 	"https://bttb.ai",
	// 	"http://localhost:3000",
	// }
	config.AllowOrigins = []string{
		"*",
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

	server.Run(utils.GetEnv("APP_PORT", ":8000"))
}
