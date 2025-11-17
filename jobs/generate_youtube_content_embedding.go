package jobs

import (
	"bttb/models"
	"bttb/utils"
	"context"
	"fmt"
	"strings"

	"github.com/go-logr/logr"
	openaiSDK "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type GenerateYouTubeContentEmbeddingJob struct {
	YouTubeID string
}

func (j GenerateYouTubeContentEmbeddingJob) Execute() error {
	// Check if embedding already exists
	hasEmbedding, err := models.HasYouTubeContentEmbedding(j.YouTubeID)
	if err != nil {
		return fmt.Errorf("failed to check embedding: %w", err)
	}
	if hasEmbedding {
		return nil // Skip if embedding already exists
	}

	// Get the content record
	content, err := models.GetYouTubeContentByYouTubeID(j.YouTubeID)
	if err != nil {
		return fmt.Errorf("failed to get content: %w", err)
	}
	if content == nil {
		return fmt.Errorf("content not found for youtube_id: %s", j.YouTubeID)
	}

	// Build text content for embedding (combine title, description, transcript, etc.)
	textParts := []string{}
	if content.Title != nil && *content.Title != "" {
		textParts = append(textParts, *content.Title)
	}
	if len(content.Topics) > 0 {
		textParts = append(textParts, strings.Join(content.Topics, ", ")+" topics")
	}
	if content.Description != nil && *content.Description != "" {
		textParts = append(textParts, *content.Description)
	}
	if content.Transcript != nil && *content.Transcript != "" {
		textParts = append(textParts, *content.Transcript)
	}
	if content.Notes != nil && *content.Notes != "" {
		textParts = append(textParts, *content.Notes)
	}
	if len(content.Keywords) > 0 {
		textParts = append(textParts, strings.Join(content.Keywords, ", ")+" keywords")
	}

	if len(textParts) == 0 {
		return fmt.Errorf("no text content available for embedding")
	}

	// Combine all text parts
	text := strings.Join(textParts, "\n\n")

	// Generate embedding using OpenAI provider pattern
	embedding, err := generateOpenAIEmbedding(text)
	if err != nil {
		return fmt.Errorf("failed to generate embedding: %w", err)
	}

	// Update the content with the embedding
	err = models.UpdateYouTubeContentEmbedding(j.YouTubeID, embedding)
	if err != nil {
		return fmt.Errorf("failed to update embedding: %w", err)
	}

	return nil
}

// generateOpenAIEmbedding calls OpenAI's embeddings API using the provider pattern
func generateOpenAIEmbedding(text string) ([]float32, error) {
	apiKey := utils.GetEnv("OPENAI_API_KEY", "")
	if apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY not configured")
	}

	// Create OpenAI SDK client using the same initialization pattern as the provider
	// (The provider uses client.NewClient internally, but for embeddings we need direct SDK access)
	openaiSDKClient := openaiSDK.NewClient(
		option.WithAPIKey(apiKey),
	)

	// Use OpenAI SDK's embeddings API
	ctx := context.Background()

	// Create embeddings request
	// Input union type: can be string, []string, or []int
	// Use OfString for single string input (wrapped with openai.String helper)
	resp, err := openaiSDKClient.Embeddings.New(ctx, openaiSDK.EmbeddingNewParams{
		Input: openaiSDK.EmbeddingNewParamsInputUnion{
			OfString: openaiSDK.String(text),
		},
		Model: openaiSDK.EmbeddingModelTextEmbedding3Small,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to call OpenAI embeddings API: %w", err)
	}

	// Extract embedding from response
	if len(resp.Data) == 0 {
		return nil, fmt.Errorf("no embedding data in response")
	}

	// Convert the embedding to []float32
	// The embedding is []float64 in the SDK, convert to []float32
	embeddingData := resp.Data[0].Embedding
	embedding := make([]float32, len(embeddingData))
	for i, v := range embeddingData {
		embedding[i] = float32(v)
	}

	return embedding, nil
}

// Enqueue helper
func EnqueueGenerateYouTubeContentEmbedding(youtubeID string) {
	select {
	case JobQueue <- GenerateYouTubeContentEmbeddingJob{YouTubeID: youtubeID}:
	default:
		logr.Discard().Info("Job queue is full, dropping embedding job", "youtube_id", youtubeID)
	}
}
