package main

import (
	"context"
	"log"

	"github.com/go-logr/zapr"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"bttb/ai/clients/openai"
	"bttb/ai/clients/openai/models"
	"bttb/ai/core/agent"
	"bttb/ai/core/agent/bootstrap"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	ctx := context.Background()

	// Create a zap logger
	config := zap.NewDevelopmentConfig()
	config.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	zLogger, err := config.Build()
	if err != nil {
		panic(err)
	}

	// Create a logr.Logger using zapr adapter
	logger := zapr.NewLogger(zLogger)

	// Create an openai provider
	provider := openai.NewProvider(&openai.ProviderOpts{
		Logger: &logger,
		// BaseURL: "https://api.openai.com/v1/responses2",
		// Port:    443,
		// APIKey:  os.Getenv("OPENAI_API_KEY"),
	})
	provider.UseModel(ctx, models.GPT4_O)

	// Create a new agent
	myAgent, err := agent.NewAgent(
		bootstrap.WithProvider(provider),
		bootstrap.WithLogger(&logger),
	)
	if err != nil {
		panic(err)
	}

	result := myAgent.RunStream(
		ctx,
		agent.WithInput("Tell me a short story"),
	)

	for delta := range result.DeltaChan {
		print(delta)
	}
}
