package routes

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bttb/models"
	"bttb/services"

	"github.com/gin-gonic/gin"
)

// Helper function to process a single video and add it to a playlist
func processVideoForPlaylist(playlistID string, videoID, title, description, thumbnailURL string, orderIndex float64) error {
	// Extract DESCRIPTION, ORDER, P.LEVEL from description
	parsedDesc, parsedOrder, parsedPLevel := services.ExtractWorkoutMeta(description)
	descToSave := parsedDesc
	if descToSave == "" {
		descToSave = description
	}

	if parsedOrder != nil {
		orderIndex = float64(*parsedOrder)
	}
	pLevel := 0
	if parsedPLevel != nil {
		pLevel = *parsedPLevel
	}

	_, err := models.UpsertWytVideo(models.WytVideo{
		YtID:         videoID,
		PlaylistID:   &playlistID,
		Title:        title,
		Description:  descToSave,
		ThumbnailURL: thumbnailURL,
		Duration:     0,
		PLevel:       pLevel,
		OrderIndex:   orderIndex,
	})
	return err
}

// syncWytPlaylistFromYouTube fetches a YouTube playlist and its items, upserting
// the playlist and every video. Returns the stored playlist and the number of
// videos processed. Shared by the admin import endpoint and the hourly refresh job.
func syncWytPlaylistFromYouTube(ytPlaylistID string) (*models.WytPlaylist, int, error) {
	yt := services.NewYouTubeService()

	title, description, err := yt.GetPlaylistDetails(ytPlaylistID)
	if err != nil {
		return nil, 0, err
	}
	playlist, err := models.UpsertWytPlaylist(&ytPlaylistID, title, description)
	if err != nil {
		return nil, 0, err
	}

	items, err := yt.GetPlaylistItems(ytPlaylistID, 50)
	if err != nil {
		return nil, 0, err
	}
	for idx, it := range items {
		if err := processVideoForPlaylist(playlist.ID, it.VideoID, it.Title, it.Description, it.ThumbnailURL, float64(idx)); err != nil {
			return nil, 0, err
		}
	}
	return playlist, len(items), nil
}

// POST /wytprocess
func processWytPlaylist(c *gin.Context) {
	var payload struct {
		PlaylistID string `json:"playlist_id,omitempty"`
		VideoID    string `json:"video_id,omitempty"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
		return
	}

	// Validate that exactly one of playlist_id or video_id is provided
	playlistID := payload.PlaylistID
	videoID := payload.VideoID

	if (playlistID == "" && videoID == "") || (playlistID != "" && videoID != "") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Provide exactly one of playlist_id or video_id"})
		return
	}

	var playlist *models.WytPlaylist
	var videosCount int

	if playlistID != "" {
		// Process playlist
		println("Processing playlistID:", playlistID)

		var err error
		playlist, videosCount, err = syncWytPlaylistFromYouTube(playlistID)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}

	} else {
		// Process single video
		println("Processing videoID:", videoID)

		yt := services.NewYouTubeService()
		title, description, thumbnailURL, err := yt.GetVideoDetails(videoID)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}

		// Create playlist with NULL ytid for individual video
		playlist, err = models.UpsertWytPlaylist(nil, title, description)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		// Process the single video
		if err = processVideoForPlaylist(playlist.ID, videoID, title, description, thumbnailURL, 0); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		videosCount = 1
	}

	c.JSON(http.StatusOK, gin.H{"playlist": playlist, "videos_count": videosCount})
}

type upsertWorkoutRequest struct {
	Name        string `json:"name" binding:"required"`
	UName       string `json:"uname"`
	PlaylistID  string `json:"wyt_playlist_id"`
	Description string `json:"description"`
}

// POST /workout/:day (YYYY-MM-DD)
func upsertWorkoutForDay(c *gin.Context) {
	dayStr := c.Param("day")
	day, err := time.Parse("2006-01-02", dayStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid day format"})
		return
	}
	var req upsertWorkoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	uname := req.UName
	if uname == "" {
		uname = sanitizeUname(req.Name)
	}
	w, err := models.UpsertWorkoutByDay(day, req.Name, uname, req.Description, req.PlaylistID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, w)
}

func sanitizeUname(s string) string {
	b := strings.Builder{}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "workout"
	}
	return strings.ToLower(out)
}

// GET /workout/:day
func getWorkoutForDay(c *gin.Context) {
	dayStr := c.Param("day")
	strict := c.Query("strict") == "true"
	var day time.Time
	var err error
	if dayStr == "today" {
		day, _ = time.Parse("2006-01-02", time.Now().Format("2006-01-02"))
	} else {
		day, err = time.Parse("2006-01-02", dayStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid day format"})
			return
		}
	}

	w, err := models.GetWorkoutByDay(day, strict)
	if w == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "workout not found"})
		return
	}

	librarianAgentID, err := models.ResolveAlias("agent", "librarian")
	if err != nil {
		librarianAgentID = ""
	}

	if w.PlaylistID == "" {
		c.JSON(http.StatusOK, gin.H{
			"workout": gin.H{
				"day":         w.Day.Format("2006-01-02"),
				"id":          w.ID,
				"name":        w.Name,
				"description": w.Description,
				"playlist_id": w.PlaylistID,
			},
			"agent_id": librarianAgentID,
		})

		return
	}

	playlist, err := models.GetWytPlaylistByID(w.PlaylistID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	videos, err := models.ListWytVideosByPlaylist(playlist.ID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"workout": gin.H{
			"day":         w.Day.Format("2006-01-02"),
			"id":          w.ID,
			"name":        w.Name,
			"description": w.Description,
			"playlist_id": w.PlaylistID,
		},
		"playlist": gin.H{
			"id":          playlist.ID,
			"ytid":        playlist.YtID,
			"title":       playlist.Title,
			"description": playlist.Description,
			"videos":      videos,
		},
		"agent_id": librarianAgentID,
	})
}

// POST /workout/progress
// Body: { workout_id, yt_video_id, event: [start|q_25|q_50|q_75|complete] }
// Requires authentication (user_id from context)
func upsertWorkoutProgress(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var body struct {
		WorkoutID string `json:"workout_id" binding:"required"`
		YtVideoID string `json:"yt_video_id" binding:"required"`
		Event     string `json:"event" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.WorkoutID == "" || body.YtVideoID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workout_id and yt_video_id are required"})
		return
	}

	event := strings.ToLower(body.Event)
	startVal, q25Val, q50Val, q75Val, completeVal := 0, 0, 0, 0, 0
	switch event {
	case "start":
		startVal = 1
	case "q_25":
		q25Val = 1
	case "q_50":
		q50Val = 1
	case "q_75":
		q75Val = 1
	case "complete":
		completeVal = 1
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event"})
		return
	}

	err := models.UpsertWorkoutTrackingProgress(models.WorkoutTracking{
		UserID:    userID,
		WorkoutID: body.WorkoutID,
		YtVideoID: body.YtVideoID,
		Start:     startVal,
		Q25:       q25Val,
		Q50:       q50Val,
		Q75:       q75Val,
		Complete:  completeVal,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// GET /workouts?limit=20&offset=0
func listWorkouts(c *gin.Context) {
	limit := 20
	offset := 0
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	if v := c.Query("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	items, err := models.ListWorkouts(limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	total, err := models.CountWorkouts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if items == nil {
		items = []models.Workout{}
	}
	c.JSON(http.StatusOK, gin.H{
		"items":  items,
		"limit":  limit,
		"offset": offset,
		"total":  total,
	})
}

// refreshWytPlaylistForDay re-fetches the YouTube playlist attached to the
// workout for the given day. Called by the hourly cron job via jobs.RefreshWytPlaylistFn.
func refreshWytPlaylistForDay(day time.Time) error {
	ytPlaylistID, err := models.GetWorkoutYouTubePlaylistIDForDay(day)
	if err == sql.ErrNoRows {
		log.Println("[WYT-REFRESH] no workout with a YouTube playlist for today, skipping")
		return nil
	}
	if err != nil {
		return fmt.Errorf("get workout playlist for %s: %w", day.Format("2006-01-02"), err)
	}

	log.Printf("[WYT-REFRESH] refreshing YouTube playlist %s for %s", ytPlaylistID, day.Format("2006-01-02"))

	playlist, count, err := syncWytPlaylistFromYouTube(ytPlaylistID)
	if err != nil {
		return fmt.Errorf("sync playlist %s: %w", ytPlaylistID, err)
	}

	log.Printf("[WYT-REFRESH] done: %d videos refreshed for playlist %s (yt: %s)", count, playlist.ID, ytPlaylistID)
	return nil
}
