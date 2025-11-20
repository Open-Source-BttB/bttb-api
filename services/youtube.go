package services

import (
	"bttb/utils"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type YouTubeService struct {
	apiKey     string
	httpClient *http.Client
}

func NewYouTubeService() *YouTubeService {
	return &YouTubeService{
		apiKey:     utils.GetEnv("YOUTUBE_API_KEY", ""),
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type ytPlaylistSnippet struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type ytPlaylistItemSnippet struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	ResourceId  struct {
		VideoId string `json:"videoId"`
	} `json:"resourceId"`
	Thumbnails map[string]struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

type ytPlaylistResponse struct {
	Items []struct {
		Snippet ytPlaylistSnippet `json:"snippet"`
	} `json:"items"`
}

type ytPlaylistItemsResponse struct {
	Items []struct {
		Snippet ytPlaylistItemSnippet `json:"snippet"`
	} `json:"items"`
	NextPageToken string `json:"nextPageToken"`
}

type ytVideoSnippet struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Thumbnails  map[string]struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

type ytVideosResponse struct {
	Items []struct {
		Snippet ytVideoSnippet `json:"snippet"`
	} `json:"items"`
}

func (s *YouTubeService) GetPlaylistDetails(playlistID string) (title, description string, err error) {
	if s.apiKey == "" {
		return "", "", errors.New("missing YOUTUBE_API_KEY")
	}
	endpoint := "https://www.googleapis.com/youtube/v3/playlists"
	q := url.Values{}
	q.Set("part", "snippet")
	q.Set("id", playlistID)
	q.Set("key", s.apiKey)
	reqUrl := endpoint + "?" + q.Encode()

	fmt.Println("YouTube playlist details request URL:", reqUrl)

	resp, err := s.httpClient.Get(reqUrl)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("youtube playlists status %d", resp.StatusCode)
	}

	var data ytPlaylistResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", err
	}

	// Log YouTube API response body for debugging.
	respBody, _ := io.ReadAll(resp.Body)
	fmt.Println("YouTube playlist details raw body:", string(respBody))
	// restore the body for later decoding
	resp.Body = io.NopCloser(bytes.NewReader(respBody))

	if len(data.Items) == 0 {
		return "", "", errors.New("playlist not found")
	}
	return data.Items[0].Snippet.Title, data.Items[0].Snippet.Description, nil
}

func (s *YouTubeService) GetVideoDetails(videoID string) (title, description, thumbnailURL string, err error) {
	if s.apiKey == "" {
		return "", "", "", errors.New("missing YOUTUBE_API_KEY")
	}
	endpoint := "https://www.googleapis.com/youtube/v3/videos"
	q := url.Values{}
	q.Set("part", "snippet")
	q.Set("id", videoID)
	q.Set("key", s.apiKey)
	reqUrl := endpoint + "?" + q.Encode()

	fmt.Println("YouTube video details request URL:", reqUrl)

	resp, err := s.httpClient.Get(reqUrl)
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", fmt.Errorf("youtube videos status %d", resp.StatusCode)
	}

	var data ytVideosResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", "", err
	}

	if len(data.Items) == 0 {
		return "", "", "", errors.New("video not found")
	}

	video := data.Items[0]
	thumb := ""
	if t, ok := video.Snippet.Thumbnails["high"]; ok && t.URL != "" {
		thumb = t.URL
	} else if t, ok := video.Snippet.Thumbnails["default"]; ok {
		thumb = t.URL
	}

	return video.Snippet.Title, video.Snippet.Description, thumb, nil
}

type PlaylistItem struct {
	VideoID      string
	Title        string
	Description  string
	ThumbnailURL string
	OrderIndex   float64
}

func (s *YouTubeService) GetPlaylistItems(playlistID string, maxPerPage int) ([]PlaylistItem, error) {
	if s.apiKey == "" {
		return nil, errors.New("missing YOUTUBE_API_KEY")
	}
	if maxPerPage <= 0 || maxPerPage > 50 {
		maxPerPage = 50
	}
	endpoint := "https://www.googleapis.com/youtube/v3/playlistItems"
	items := []PlaylistItem{}
	nextToken := ""
	for {
		q := url.Values{}
		q.Set("part", "snippet")
		q.Set("playlistId", playlistID)
		q.Set("key", s.apiKey)
		q.Set("maxResults", fmt.Sprintf("%d", maxPerPage))
		if nextToken != "" {
			q.Set("pageToken", nextToken)
		}
		reqUrl := endpoint + "?" + q.Encode()
		resp, err := s.httpClient.Get(reqUrl)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, fmt.Errorf("youtube playlistItems status %d", resp.StatusCode)
		}
		var data ytPlaylistItemsResponse
		if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body.Close()
		for idx, it := range data.Items {
			thumb := ""
			if t, ok := it.Snippet.Thumbnails["high"]; ok && t.URL != "" {
				thumb = t.URL
			} else if t, ok := it.Snippet.Thumbnails["default"]; ok {
				thumb = t.URL
			}
			items = append(items, PlaylistItem{
				VideoID:      it.Snippet.ResourceId.VideoId,
				Title:        it.Snippet.Title,
				Description:  it.Snippet.Description,
				ThumbnailURL: thumb,
				OrderIndex:   float64(len(items) + idx),
			})
		}
		if data.NextPageToken == "" {
			break
		}
		nextToken = data.NextPageToken
		time.Sleep(100 * time.Millisecond)
	}
	return items, nil
}

var descPattern = regexp.MustCompile(`([A-Za-z0-9.\-]+):([^\n]*)`)

func ParseDescription(description string) map[string]string {
	out := map[string]string{}
	if description == "" {
		return out
	}
	matches := descPattern.FindAllStringSubmatch(description, -1)
	for _, m := range matches {
		if len(m) >= 3 {
			out[m[1]] = m[2]
		}
	}
	return out
}

// ExtractWorkoutMeta parses multi-line descriptions of the form:
// DESCRIPTION: ...
// ORDER:123
// P.LEVEL:2
// and returns typed fields. Missing values are returned as nil/defaults.
func ExtractWorkoutMeta(fullDescription string) (desc string, orderIndex *int, pLevel *int) {
	if fullDescription == "" {
		return "", nil, nil
	}
	lines := strings.Split(fullDescription, "\n")
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "DESCRIPTION:") {
			v := strings.TrimSpace(strings.TrimPrefix(l, "DESCRIPTION:"))
			if v != "" {
				desc = v
			}
		} else if strings.HasPrefix(l, "ORDER:") {
			v := strings.TrimSpace(strings.TrimPrefix(l, "ORDER:"))
			if n, err := strconv.Atoi(v); err == nil {
				orderIndex = &n
			}
		} else if strings.HasPrefix(l, "P.LEVEL:") {
			v := strings.TrimSpace(strings.TrimPrefix(l, "P.LEVEL:"))
			if n, err := strconv.Atoi(v); err == nil {
				pLevel = &n
			}
		}
	}
	return desc, orderIndex, pLevel
}
