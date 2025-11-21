package routes

import (
	"bttb/jobs"
	"bttb/models"
	"bttb/tools"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

// uploadYouTubeContentCSV handles CSV file upload and processes it into youtube_content table
// POST /youtube/content/upload-csv
func uploadYouTubeContentCSV(c *gin.Context) {
	fileHeader, err := c.FormFile("csv")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing or invalid csv file"})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to open file"})
		return
	}
	defer file.Close()

	// Try to handle encoding issues - read file and convert if needed
	// First, read all bytes to detect encoding
	fileBytes, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read file"})
		return
	}

	// Check if bytes are valid UTF-8
	var utf8String string
	if utf8.Valid(fileBytes) {
		// Already valid UTF-8
		utf8String = string(fileBytes)
	} else {
		// Try to convert from Windows-1252 to UTF-8 (common CSV encoding issue)
		decoder := charmap.Windows1252.NewDecoder()
		utf8Bytes, _, err := transform.Bytes(decoder, fileBytes)
		if err == nil && utf8.Valid(utf8Bytes) {
			utf8String = string(utf8Bytes)
		} else {
			// Fallback: clean invalid UTF-8 bytes
			utf8String = cleanUTF8Bytes(fileBytes)
		}
	}

	// Parse CSV from cleaned string
	reader := csv.NewReader(strings.NewReader(utf8String))
	reader.FieldsPerRecord = -1 // Allow variable number of fields
	reader.LazyQuotes = true    // Allow unquoted quotes in fields
	reader.TrimLeadingSpace = true

	// Read header row
	header, err := reader.Read()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("failed to read CSV header: %v", err)})
		return
	}

	// Normalize header (trim spaces, lowercase for matching)
	headerMap := make(map[string]int)
	for i, h := range header {
		normalized := strings.TrimSpace(strings.ToLower(h))
		headerMap[normalized] = i
	}

	// Map CSV headers to column names (with multiple possible variations)
	columnMap := map[string][]string{
		"title":       {"title"},
		"prog_id":     {"old_prog_id"},
		"prog_name":   {"program long name"},
		"prog_date":   {"date (from agendas)", "date"},
		"speakers":    {"speakers"},
		"topics":      {"topics"},
		"notes":       {"notes"},
		"transcript":  {"transcript"},
		"description": {"description", "short description"},
		"youtube_id":  {"youtube video", "youtube link"},
		"scripture":   {"scripture"},
		"respond":     {"respond"},
		"prayer":      {"prayer"},
		"keywords":    {"keywords"},
	}

	// Find column indices by trying multiple header variations
	columnIndices := make(map[string]int)
	for dbCol, csvHeaderVariations := range columnMap {
		found := false
		for _, variation := range csvHeaderVariations {
			normalized := strings.ToLower(strings.TrimSpace(variation))
			if idx, ok := headerMap[normalized]; ok {
				columnIndices[dbCol] = idx
				found = true
				break
			}
		}
		if !found {
			// Try direct match with header (case-insensitive)
			for i, h := range header {
				if strings.EqualFold(strings.TrimSpace(h), dbCol) {
					columnIndices[dbCol] = i
					found = true
					break
				}
			}
		}
	}

	// Read and process rows
	var contents []models.YouTubeContent
	rowNum := 1
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("failed to read CSV row %d: %v", rowNum+1, err)})
			return
		}

		content := models.YouTubeContent{}

		// Helper to get value safely and clean UTF-8
		getValue := func(col string) string {
			if idx, ok := columnIndices[col]; ok && idx < len(row) {
				val := strings.TrimSpace(row[idx])
				// Clean invalid UTF-8 sequences
				return cleanUTF8(val)
			}
			return ""
		}

		// Parse fields
		if val := getValue("title"); val != "" {
			content.Title = &val
		}

		if val := getValue("prog_id"); val != "" {
			content.ProgID = &val
		}

		if val := getValue("prog_name"); val != "" {
			content.ProgName = &val
		}

		if val := getValue("prog_date"); val != "" {
			// Parse multiple dates (comma-separated)
			content.ProgDate = parseDateArray(val, rowNum+1)
		}

		// Parse array fields (comma-separated)
		if val := getValue("speakers"); val != "" {
			content.Speakers = parseArrayField(val)
		}

		if val := getValue("topics"); val != "" {
			content.Topics = parseArrayField(val)
		}

		if val := getValue("notes"); val != "" {
			content.Notes = &val
		}

		if val := getValue("transcript"); val != "" {
			content.Transcript = &val
		}

		if val := getValue("description"); val != "" {
			content.Description = &val
		}

		// Extract YouTube ID from URL
		if val := getValue("youtube_id"); val != "" {
			youtubeID := extractYouTubeID(val)
			if youtubeID != "" {
				content.YouTubeID = &youtubeID
			}
		}

		// Parse Scripture array (handles formats like "Jeremiah 29:11, Psalm 25:16-18")
		if val := getValue("scripture"); val != "" {
			content.Scripture = parseScriptureArray(val)
		}

		if val := getValue("respond"); val != "" {
			content.Respond = &val
		}

		if val := getValue("prayer"); val != "" {
			content.Prayer = &val
		}

		if val := getValue("keywords"); val != "" {
			content.Keywords = parseArrayField(val)
		}

		contents = append(contents, content)
		rowNum++
	}

	// Bulk insert
	insertedCount, err := models.BulkInsertYouTubeContent(contents)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to insert data: %v", err)})
		return
	}

	// Enqueue embedding jobs for rows with youtube_id
	// Skip rows that already have embeddings
	// Get maxEmbeddingJobs from query parameter or form data, default to 10
	maxEmbeddingJobs := 10
	if maxJobsStr := c.Query("max_embedding_jobs"); maxJobsStr != "" {
		if parsed, err := strconv.Atoi(maxJobsStr); err == nil && parsed > 0 {
			maxEmbeddingJobs = parsed
		}
	} else if maxJobsStr := c.PostForm("max_embedding_jobs"); maxJobsStr != "" {
		if parsed, err := strconv.Atoi(maxJobsStr); err == nil && parsed > 0 {
			maxEmbeddingJobs = parsed
		}
	}
	embeddingJobsEnqueued := 0
	for _, content := range contents {
		if embeddingJobsEnqueued >= maxEmbeddingJobs {
			break
		}
		if content.YouTubeID != nil && *content.YouTubeID != "" {
			// Check if embedding already exists
			hasEmbedding, err := models.HasYouTubeContentEmbedding(*content.YouTubeID)
			if err == nil && !hasEmbedding {
				jobs.EnqueueGenerateYouTubeContentEmbedding(*content.YouTubeID)
				embeddingJobsEnqueued++
			}
		}
		// Prevent processing more than needed
		// if i >= maxEmbeddingJobs*2 {
		// 	break
		// }
	}

	c.JSON(http.StatusOK, gin.H{
		"message":              "CSV processed successfully",
		"rows_processed":       rowNum - 1,
		"rows_inserted":        insertedCount,
		"embedding_jobs_added": embeddingJobsEnqueued,
	})
}

// parseDateArray parses a comma-separated string of dates into []time.Time
// Handles formats like: "10-May-20", "May 12, 2020", "May 12, 2020, September 3, 2020"
func parseDateArray(s string, rowNum int) []time.Time {
	if s == "" {
		return nil
	}

	// Use regex to extract date patterns instead of splitting by comma
	// This handles dates that contain commas properly
	parts := extractDatesFromString(s)

	dateFormats := []string{
		"2-Jan-06",        // 10-May-20
		"02-Jan-06",       // 10-May-20 (with leading zero)
		"2-Jan-2006",      // 10-May-2020
		"02-Jan-2006",     // 10-May-2020 (with leading zero)
		"January 2, 2006", // May 12, 2020
		"Jan 2, 2006",     // May 12, 2020 (abbreviated)
		"2006-01-02",      // 2020-05-12
		"01/02/2006",      // 05/12/2020
		"1/2/2006",        // 5/12/2020 (no leading zeros)
		"01-02-2006",      // 05-12-2020
		"2006/01/02",      // 2020/05/12
		"2 January 2006",  // 12 May 2020
		"2 Jan 2006",      // 12 May 2020 (abbreviated)
	}

	result := make([]time.Time, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}

		var parsedDate time.Time
		var dateErr error
		parsed := false

		for _, format := range dateFormats {
			parsedDate, dateErr = time.Parse(format, trimmed)
			if dateErr == nil {
				result = append(result, parsedDate)
				parsed = true
				break
			}
		}

		if !parsed {
			fmt.Printf("Warning: failed to parse date '%s' in row %d\n", trimmed, rowNum)
		}
	}

	return result
}

// extractDatesFromString extracts date patterns from a string using regex
// Handles formats like: "April 8, 2020, June 8, 2025"
func extractDatesFromString(s string) []string {
	// List of month names (full and abbreviated)
	months := []string{
		"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
		"Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Sept", "Oct", "Nov", "Dec",
	}

	// Build regex pattern for month names (case-insensitive)
	monthPattern := strings.Join(months, "|")

	// Pattern 1: "Month Day, Year" format (e.g., "April 8, 2020")
	// This matches: month name, space, 1-2 digits, comma, space, 4 digits
	pattern1 := regexp.MustCompile(`(?i)(` + monthPattern + `)\s+(\d{1,2}),\s+(\d{4})`)

	// Pattern 2: "Day-Month-Year" format (e.g., "10-May-20" or "10-May-2020")
	pattern2 := regexp.MustCompile(`(?i)(\d{1,2})-([A-Za-z]{3,9})-(\d{2,4})`)

	// Pattern 3: "YYYY-MM-DD" or "YYYY/MM/DD" formats
	pattern3 := regexp.MustCompile(`(\d{4})[-/](\d{1,2})[-/](\d{1,2})`)
	// Pattern 4: "MM/DD/YYYY" or "MM-DD-YYYY" formats
	pattern4 := regexp.MustCompile(`(\d{1,2})[-/](\d{1,2})[-/](\d{4})`)

	var dates []string

	// Find all matches for pattern 1 (Month Day, Year) - this is the most common format
	matches1 := pattern1.FindAllString(s, -1)
	dates = append(dates, matches1...)

	// Find all matches for pattern 2 (Day-Month-Year)
	matches2 := pattern2.FindAllString(s, -1)
	dates = append(dates, matches2...)

	// Find all matches for pattern 3 and 4 (ISO and slash formats)
	matches3 := pattern3.FindAllString(s, -1)
	dates = append(dates, matches3...)
	matches4 := pattern4.FindAllString(s, -1)
	dates = append(dates, matches4...)

	// Remove duplicates while preserving order
	seen := make(map[string]bool)
	result := make([]string, 0, len(dates))
	for _, date := range dates {
		trimmed := strings.TrimSpace(date)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			result = append(result, trimmed)
		}
	}

	return result
}

// parseArrayField parses a comma-separated string into an array
func parseArrayField(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// parseScriptureArray parses scripture references (handles formats like "Jeremiah 29:11, Psalm 25:16-18")
func parseScriptureArray(s string) []string {
	if s == "" {
		return nil
	}
	// Split by comma, but be careful with verse ranges
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// cleanUTF8 removes invalid UTF-8 sequences from a string
func cleanUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}

	// Convert to valid UTF-8 by replacing invalid sequences
	var result strings.Builder
	result.Grow(len(s) + len(s)/4) // Pre-allocate with some extra space

	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 1 {
			// Invalid UTF-8 byte, replace with space
			result.WriteRune(' ')
			s = s[1:]
		} else {
			result.WriteRune(r)
			s = s[size:]
		}
	}
	return result.String()
}

// cleanUTF8Bytes removes invalid UTF-8 sequences from bytes and converts to string
func cleanUTF8Bytes(b []byte) string {
	var result strings.Builder
	result.Grow(len(b) + len(b)/4)

	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			// Invalid UTF-8 byte, replace with space
			result.WriteRune(' ')
			b = b[1:]
		} else {
			result.WriteRune(r)
			b = b[size:]
		}
	}
	return result.String()
}

// extractYouTubeID extracts YouTube video ID from various URL formats
func extractYouTubeID(urlOrID string) string {
	if urlOrID == "" {
		return ""
	}

	// Clean UTF-8 first
	urlOrID = cleanUTF8(urlOrID)

	// If it's already just an ID (11 characters, alphanumeric)
	if matched, _ := regexp.MatchString(`^[a-zA-Z0-9_-]{11}$`, urlOrID); matched {
		return urlOrID
	}

	// Common YouTube URL patterns
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?:youtube\.com\/watch\?v=|youtu\.be\/|youtube\.com\/embed\/)([a-zA-Z0-9_-]{11})`),
		regexp.MustCompile(`youtube\.com\/.*[?&]v=([a-zA-Z0-9_-]{11})`),
	}

	for _, pattern := range patterns {
		matches := pattern.FindStringSubmatch(urlOrID)
		if len(matches) > 1 {
			return matches[1]
		}
	}

	// If no pattern matches, return empty string
	return ""
}

// searchYouTubeContent handles search requests for YouTube content using vector similarity
// POST /youtube/content/search
func searchYouTubeContent(c *gin.Context) {
	var req struct {
		Query string `json:"query" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body. 'query' field is required"})
		return
	}

	if strings.TrimSpace(req.Query) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Query cannot be empty"})
		return
	}

	// Call the SearchYouTubeContent tool function directly
	ctx := context.Background()
	params := &tools.SearchYouTubeContentParams{
		Query: req.Query,
	}
	result, err := tools.SearchYouTubeContent(ctx, params)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Search failed: %v", err)})
		return
	}

	c.JSON(http.StatusOK, result)
}
