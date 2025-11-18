package tools

import (
	"bttb/models"
	"bttb/utils"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	openaiSDK "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

const SearchYouTubeContentToolName string = "search_youtube_content"
const SearchYouTubeContentToolDescription string = "Search for relevant YouTube content using semantic similarity. Use this tool when the user asks about topics, themes, or wants video suggestions. Returns 1-3 most relevant videos based on the query."

// SearchYouTubeContentJSONSchema defines arguments the LLM should provide when calling this tool.
const SearchYouTubeContentJSONSchema string = `{
  "title": "` + SearchYouTubeContentToolName + `",
  "description": "` + SearchYouTubeContentToolDescription + `",
  "type": "object",
  "properties": {
    "query": {
      "type": "string",
      "description": "The search query describing what YouTube content to find. Be specific about topics, themes, or concepts the user is interested in."
    }
  },
  "required": ["query"],
  "additionalProperties": false
}`

type searchYouTubeContentParams struct {
	Query string `json:"query"`
}

// generateQueryEmbedding generates an embedding for the search query using OpenAI
func generateQueryEmbedding(text string) ([]float32, error) {
	apiKey := utils.GetEnv("OPENAI_API_KEY", "")
	if apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY not configured")
	}

	openaiSDKClient := openaiSDK.NewClient(
		option.WithAPIKey(apiKey),
	)

	ctx := context.Background()

	resp, err := openaiSDKClient.Embeddings.New(ctx, openaiSDK.EmbeddingNewParams{
		Input: openaiSDK.EmbeddingNewParamsInputUnion{
			OfString: openaiSDK.String(text),
		},
		Model: openaiSDK.EmbeddingModelTextEmbedding3Small,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to call OpenAI embeddings API: %w", err)
	}

	if len(resp.Data) == 0 {
		return nil, errors.New("no embedding data in response")
	}

	// Convert []float64 to []float32
	embeddingData := resp.Data[0].Embedding
	embedding := make([]float32, len(embeddingData))
	for i, v := range embeddingData {
		embedding[i] = float32(v)
	}

	return embedding, nil
}

// SearchYouTubeContent searches for YouTube content using vector similarity search
func SearchYouTubeContent(ctx context.Context, args *searchYouTubeContentParams) (interface{}, error) {
	log.Println("SearchYouTubeContent called with args:", args)
	if args == nil {
		return nil, errors.New("missing arguments")
	}

	query := strings.TrimSpace(args.Query)
	if query == "" {
		return nil, errors.New("query is required")
	}

	// Always return top 5 most relevant results
	limit := 5

	// Generate embedding for the query
	queryEmbedding, err := generateQueryEmbedding(query)
	if err != nil {
		return nil, fmt.Errorf("failed to generate query embedding: %w", err)
	}

	// Search for similar content
	results, err := models.SearchYouTubeContentByEmbedding(queryEmbedding, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to search YouTube content: %w", err)
	}

	// Format results for the LLM
	formattedResults := make([]map[string]interface{}, 0, len(results))
	for _, content := range results {
		result := map[string]interface{}{
			"youtube_id": "",
			"title":      "",
		}

		if content.YouTubeID != nil {
			result["youtube_id"] = *content.YouTubeID
		}
		if content.Title != nil {
			result["title"] = *content.Title
		}
		if content.Description != nil && *content.Description != "" {
			result["description"] = *content.Description
		}
		if len(content.Topics) > 0 {
			result["topics"] = content.Topics
		}
		if len(content.Speakers) > 0 {
			result["speakers"] = content.Speakers
		}
		if len(content.Keywords) > 0 {
			result["keywords"] = content.Keywords
		}

		formattedResults = append(formattedResults, result)
	}

	return map[string]interface{}{
		"query":   query,
		"results": formattedResults,
		"count":   len(formattedResults),
	}, nil
}
