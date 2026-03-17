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

const SearchYouTubeContentToolName string = "get_relevant_videos"
const SearchYouTubeContentToolDescription string = "Return a list of videos from the internal video database. Never use real YouTube data."

// SearchYouTubeContentJSONSchema defines arguments the LLM should provide when calling this tool.
const SearchYouTubeContentJSONSchema string = `{
  "title": "` + SearchYouTubeContentToolName + `",
  "description": "` + SearchYouTubeContentToolDescription + `",
  "type": "object",
  "properties": {
    "query": {
      "type": "string",
      "description": "Semantic query to search for relevant videos. Use AT LEAST two words (e.g., 'prayer for anxiety', 'lust and joy'). Be specific about topics, themes, or concepts the user is interested in."
    }
  },
  "required": ["query"],
  "additionalProperties": false
}`

// SearchYouTubeContentParams represents the parameters for the SearchYouTubeContent tool
type SearchYouTubeContentParams struct {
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
func SearchYouTubeContent(ctx context.Context, args *SearchYouTubeContentParams) (interface{}, error) {
	log.Println("SearchYouTubeContent called with args:", args)
	if args == nil {
		return nil, errors.New("missing arguments")
	}

	query := strings.TrimSpace(args.Query)
	if query == "" {
		return nil, errors.New("query is required")
	}

	// Always return top 1 most relevant results
	limit := 1

	// Generate embedding for the query
	queryEmbedding, err := generateQueryEmbedding(query)
	if err != nil {
		return nil, fmt.Errorf("failed to generate query embedding: %w", err)
	}

	// Auto-exclude videos already recommended in this conversation to avoid repeats.
	conversationID, _ := ctx.Value("conversation_id").(string)
	conversationID = strings.TrimSpace(conversationID)
	var exclude []string
	if conversationID != "" {
		if ids, err := models.ListYoutubeRVTrackingYouTubeIDsByConversationID(conversationID); err == nil {
			exclude = ids
		} else {
			log.Printf("SearchYouTubeContent: failed to load excludes for conversation_id=%s: %v", conversationID, err)
		}
	}

	// Search for similar content
	results, err := models.SearchYouTubeContentByEmbedding(queryEmbedding, limit, exclude)
	if err != nil {
		return nil, fmt.Errorf("failed to search YouTube content: %w", err)
	}

	// Format results for the LLM
	formattedResults := make([]map[string]interface{}, 0, len(results))
	videoIDs := make([]string, 0, len(results))
	for _, content := range results {
		result := map[string]interface{}{
			"youtube_id": "",
			"title":      "",
		}

		if content.YouTubeID != nil {
			result["youtube_id"] = *content.YouTubeID
			videoIDs = append(videoIDs, *content.YouTubeID)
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

	// Persist recommendation records for later progress tracking/reporting.
	userID, _ := ctx.Value("user_id").(string)
	userID = strings.TrimSpace(userID)
	if userID != "" && conversationID != "" && len(videoIDs) > 0 {
		if err := models.BulkInsertYoutubeRVTracking(userID, conversationID, query, videoIDs); err != nil {
			log.Printf("SearchYouTubeContent: failed to persist youtube_rv_tracking records: %v", err)
		}
	}

	return map[string]interface{}{
		"query":   query,
		"results": formattedResults,
		"count":   len(formattedResults),
	}, nil
}
