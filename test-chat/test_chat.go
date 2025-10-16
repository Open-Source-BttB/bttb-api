package main

import (
	"bttb/routes"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	// Set a test OpenAI API key
	os.Setenv("OPENAI_API_KEY", "test-key-for-testing")

	// Create Gin router
	gin.SetMode(gin.TestMode)
	router := gin.New()

	// Register routes
	routes.RegisterRoutes(router)

	// Create test request
	testRequest := routes.ChatRequest{
		Messages: []routes.Message{
			{Role: "user", Content: "Tell me a three sentence bedtime story about a unicorn."},
		},
		ToolsState: map[string]interface{}{
			"weather": false,
		},
	}

	// Convert to JSON
	jsonData, err := json.Marshal(testRequest)
	if err != nil {
		log.Fatal("Failed to marshal request:", err)
	}

	// Create HTTP request
	req, err := http.NewRequest("POST", "/chat", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatal("Failed to create request:", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Create response recorder
	w := httptest.NewRecorder()

	// Make the request
	router.ServeHTTP(w, req)

	// Check response
	fmt.Printf("Status Code: %d\n", w.Code)
	fmt.Printf("Response Headers: %v\n", w.Header())

	// For a streaming response, we'd expect specific SSE headers
	if contentType := w.Header().Get("Content-Type"); contentType != "" {
		fmt.Printf("Content-Type: %s\n", contentType)
	}

	fmt.Println("\nNote: This is a test. In production, this would stream OpenAI responses.")
	fmt.Println("To test with a real OpenAI API key, set OPENAI_API_KEY in your environment.")
}
