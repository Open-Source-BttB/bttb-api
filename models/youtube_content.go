package models

import (
	"bttb/db"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
)

type YouTubeContent struct {
	ID          string      `json:"id"`
	Title       *string     `json:"title,omitempty"`
	ProgID      *string     `json:"prog_id,omitempty"`
	ProgName    *string     `json:"prog_name,omitempty"`
	ProgDate    []time.Time `json:"prog_date,omitempty"` // Array of dates
	Speakers    []string    `json:"speakers,omitempty"`
	Topics      []string    `json:"topics,omitempty"`
	Notes       *string     `json:"notes,omitempty"`
	Transcript  *string     `json:"transcript,omitempty"`
	Description *string     `json:"description,omitempty"`
	YouTubeID   *string     `json:"youtube_id,omitempty"`
	Scripture   []string    `json:"scripture,omitempty"`
	Respond     *string     `json:"respond,omitempty"`
	Prayer      *string     `json:"prayer,omitempty"`
	Keywords    []string    `json:"keywords,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// UpsertYouTubeContent inserts or updates YouTube content (upserts by youtube_id or prog_id)
func UpsertYouTubeContent(content YouTubeContent) (*YouTubeContent, error) {
	// Use youtube_id or prog_id for conflict resolution
	conflictColumn := "youtube_id"
	conflictValue := content.YouTubeID
	if conflictValue == nil || *conflictValue == "" {
		conflictColumn = "prog_id"
		conflictValue = content.ProgID
	}

	var query string
	if conflictValue != nil && *conflictValue != "" {
		query = fmt.Sprintf(`
        INSERT INTO youtube_content (
            title, prog_id, prog_name, prog_date, speakers, topics, notes,
            transcript, description, youtube_id, scripture, respond, prayer, keywords
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
        ON CONFLICT (%s) DO UPDATE SET
            title = EXCLUDED.title,
            prog_id = EXCLUDED.prog_id,
            prog_name = EXCLUDED.prog_name,
            prog_date = EXCLUDED.prog_date,
            speakers = EXCLUDED.speakers,
            topics = EXCLUDED.topics,
            notes = EXCLUDED.notes,
            transcript = EXCLUDED.transcript,
            description = EXCLUDED.description,
            youtube_id = EXCLUDED.youtube_id,
            scripture = EXCLUDED.scripture,
            respond = EXCLUDED.respond,
            prayer = EXCLUDED.prayer,
            keywords = EXCLUDED.keywords,
            updated_at = NOW()
        RETURNING id, title, prog_id, prog_name, prog_date, speakers, topics, notes,
                  transcript, description, youtube_id, scripture, respond, prayer, keywords,
                  created_at, updated_at
    `, conflictColumn)
	} else {
		query = `
        INSERT INTO youtube_content (
            title, prog_id, prog_name, prog_date, speakers, topics, notes,
            transcript, description, youtube_id, scripture, respond, prayer, keywords
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
        RETURNING id, title, prog_id, prog_name, prog_date, speakers, topics, notes,
                  transcript, description, youtube_id, scripture, respond, prayer, keywords,
                  created_at, updated_at
    `
	}

	// Convert []time.Time to pq.Array for DATE[] column
	var progDateArray interface{}
	if len(content.ProgDate) > 0 {
		progDateArray = pq.Array(content.ProgDate)
	} else {
		progDateArray = pq.Array([]time.Time{})
	}

	row := db.DB.QueryRow(query,
		content.Title,
		content.ProgID,
		content.ProgName,
		progDateArray,
		pq.Array(content.Speakers),
		pq.Array(content.Topics),
		content.Notes,
		content.Transcript,
		content.Description,
		content.YouTubeID,
		pq.Array(content.Scripture),
		content.Respond,
		content.Prayer,
		pq.Array(content.Keywords),
	)

	var result YouTubeContent
	var title, progID, progName, notes, transcript, description, youtubeID, respond, prayer sql.NullString
	var progDateArrayScan pq.StringArray // Scan as string array first, then parse
	var speakers, topics, scripture, keywords pq.StringArray

	err := row.Scan(
		&result.ID,
		&title,
		&progID,
		&progName,
		&progDateArrayScan,
		&speakers,
		&topics,
		&notes,
		&transcript,
		&description,
		&youtubeID,
		&scripture,
		&respond,
		&prayer,
		&keywords,
		&result.CreatedAt,
		&result.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if title.Valid {
		result.Title = &title.String
	}
	if progID.Valid {
		result.ProgID = &progID.String
	}
	if progName.Valid {
		result.ProgName = &progName.String
	}
	// Convert string array back to []time.Time (PostgreSQL DATE[] returns as string array)
	if len(progDateArrayScan) > 0 {
		result.ProgDate = make([]time.Time, 0, len(progDateArrayScan))
		for _, dateStr := range progDateArrayScan {
			if parsedDate, err := time.Parse("2006-01-02", dateStr); err == nil {
				result.ProgDate = append(result.ProgDate, parsedDate)
			}
		}
	}
	result.Speakers = []string(speakers)
	result.Topics = []string(topics)
	if notes.Valid {
		result.Notes = &notes.String
	}
	if transcript.Valid {
		result.Transcript = &transcript.String
	}
	if description.Valid {
		result.Description = &description.String
	}
	if youtubeID.Valid {
		result.YouTubeID = &youtubeID.String
	}
	result.Scripture = []string(scripture)
	if respond.Valid {
		result.Respond = &respond.String
	}
	if prayer.Valid {
		result.Prayer = &prayer.String
	}
	result.Keywords = []string(keywords)

	return &result, nil
}

// BulkInsertYouTubeContent inserts multiple YouTube content records
// Uses ON CONFLICT to update existing records based on youtube_id or prog_id
func BulkInsertYouTubeContent(contents []YouTubeContent) (int, error) {
	if len(contents) == 0 {
		return 0, nil
	}

	tx, err := db.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// Prepare statement with ON CONFLICT for youtube_id
	stmtYoutubeID, err := tx.Prepare(`
        INSERT INTO youtube_content (
            title, prog_id, prog_name, prog_date, speakers, topics, notes,
            transcript, description, youtube_id, scripture, respond, prayer, keywords
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
        ON CONFLICT (youtube_id) DO UPDATE SET
            title = EXCLUDED.title,
            prog_id = EXCLUDED.prog_id,
            prog_name = EXCLUDED.prog_name,
            prog_date = EXCLUDED.prog_date,
            speakers = EXCLUDED.speakers,
            topics = EXCLUDED.topics,
            notes = EXCLUDED.notes,
            transcript = EXCLUDED.transcript,
            description = EXCLUDED.description,
            scripture = EXCLUDED.scripture,
            respond = EXCLUDED.respond,
            prayer = EXCLUDED.prayer,
            keywords = EXCLUDED.keywords,
            updated_at = NOW()
    `)
	if err != nil {
		return 0, err
	}
	defer stmtYoutubeID.Close()

	// Prepare statement with ON CONFLICT for prog_id (when youtube_id is null)
	stmtProgID, err := tx.Prepare(`
        INSERT INTO youtube_content (
            title, prog_id, prog_name, prog_date, speakers, topics, notes,
            transcript, description, youtube_id, scripture, respond, prayer, keywords
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
        ON CONFLICT (prog_id) DO UPDATE SET
            title = EXCLUDED.title,
            prog_name = EXCLUDED.prog_name,
            prog_date = EXCLUDED.prog_date,
            speakers = EXCLUDED.speakers,
            topics = EXCLUDED.topics,
            notes = EXCLUDED.notes,
            transcript = EXCLUDED.transcript,
            description = EXCLUDED.description,
            youtube_id = EXCLUDED.youtube_id,
            scripture = EXCLUDED.scripture,
            respond = EXCLUDED.respond,
            prayer = EXCLUDED.prayer,
            keywords = EXCLUDED.keywords,
            updated_at = NOW()
    `)
	if err != nil {
		return 0, err
	}
	defer stmtProgID.Close()

	// Prepare statement for insert without conflict (when both are null)
	stmtInsert, err := tx.Prepare(`
        INSERT INTO youtube_content (
            title, prog_id, prog_name, prog_date, speakers, topics, notes,
            transcript, description, youtube_id, scripture, respond, prayer, keywords
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
    `)
	if err != nil {
		return 0, err
	}
	defer stmtInsert.Close()

	insertedCount := 0
	for _, content := range contents {
		var err error
		hasYoutubeID := content.YouTubeID != nil && *content.YouTubeID != ""
		hasProgID := content.ProgID != nil && *content.ProgID != ""

		// Convert []time.Time to pq.Array for DATE[] column
		var progDateArray interface{}
		if len(content.ProgDate) > 0 {
			progDateArray = pq.Array(content.ProgDate)
		} else {
			progDateArray = pq.Array([]time.Time{})
		}

		if hasYoutubeID {
			_, err = stmtYoutubeID.Exec(
				content.Title,
				content.ProgID,
				content.ProgName,
				progDateArray,
				pq.Array(content.Speakers),
				pq.Array(content.Topics),
				content.Notes,
				content.Transcript,
				content.Description,
				content.YouTubeID,
				pq.Array(content.Scripture),
				content.Respond,
				content.Prayer,
				pq.Array(content.Keywords),
			)
		} else if hasProgID {
			_, err = stmtProgID.Exec(
				content.Title,
				content.ProgID,
				content.ProgName,
				progDateArray,
				pq.Array(content.Speakers),
				pq.Array(content.Topics),
				content.Notes,
				content.Transcript,
				content.Description,
				content.YouTubeID,
				pq.Array(content.Scripture),
				content.Respond,
				content.Prayer,
				pq.Array(content.Keywords),
			)
		} else {
			_, err = stmtInsert.Exec(
				content.Title,
				content.ProgID,
				content.ProgName,
				progDateArray,
				pq.Array(content.Speakers),
				pq.Array(content.Topics),
				content.Notes,
				content.Transcript,
				content.Description,
				content.YouTubeID,
				pq.Array(content.Scripture),
				content.Respond,
				content.Prayer,
				pq.Array(content.Keywords),
			)
		}

		if err != nil {
			return insertedCount, fmt.Errorf("failed to insert row: %w", err)
		}
		insertedCount++
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return insertedCount, nil
}

// HasYouTubeContentEmbedding checks if a content record has an embedding
func HasYouTubeContentEmbedding(youtubeID string) (bool, error) {
	if youtubeID == "" {
		return false, nil
	}

	var hasEmbedding bool
	err := db.DB.QueryRow(`
		SELECT embedding IS NOT NULL 
		FROM youtube_content 
		WHERE youtube_id = $1
	`, youtubeID).Scan(&hasEmbedding)

	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return hasEmbedding, nil
}

// GetYouTubeContentByYouTubeID retrieves a YouTube content record by youtube_id
func GetYouTubeContentByYouTubeID(youtubeID string) (*YouTubeContent, error) {
	if youtubeID == "" {
		return nil, nil
	}

	row := db.DB.QueryRow(`
		SELECT id, title, prog_id, prog_name, prog_date, speakers, topics, notes,
		       transcript, description, youtube_id, scripture, respond, prayer, keywords,
		       created_at, updated_at
		FROM youtube_content
		WHERE youtube_id = $1
	`, youtubeID)

	var content YouTubeContent
	var title, progID, progName, notes, transcript, description, youtubeIDScan, respond, prayer sql.NullString
	var progDateArrayScan pq.StringArray
	var speakers, topics, scripture, keywords pq.StringArray

	err := row.Scan(
		&content.ID,
		&title,
		&progID,
		&progName,
		&progDateArrayScan,
		&speakers,
		&topics,
		&notes,
		&transcript,
		&description,
		&youtubeIDScan,
		&scripture,
		&respond,
		&prayer,
		&keywords,
		&content.CreatedAt,
		&content.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if title.Valid {
		content.Title = &title.String
	}
	if progID.Valid {
		content.ProgID = &progID.String
	}
	if progName.Valid {
		content.ProgName = &progName.String
	}
	// Convert string array back to []time.Time
	if len(progDateArrayScan) > 0 {
		content.ProgDate = make([]time.Time, 0, len(progDateArrayScan))
		for _, dateStr := range progDateArrayScan {
			if parsedDate, err := time.Parse("2006-01-02", dateStr); err == nil {
				content.ProgDate = append(content.ProgDate, parsedDate)
			}
		}
	}
	content.Speakers = []string(speakers)
	content.Topics = []string(topics)
	if notes.Valid {
		content.Notes = &notes.String
	}
	if transcript.Valid {
		content.Transcript = &transcript.String
	}
	if description.Valid {
		content.Description = &description.String
	}
	if youtubeIDScan.Valid {
		content.YouTubeID = &youtubeIDScan.String
	}
	content.Scripture = []string(scripture)
	if respond.Valid {
		content.Respond = &respond.String
	}
	if prayer.Valid {
		content.Prayer = &prayer.String
	}
	content.Keywords = []string(keywords)

	return &content, nil
}

// UpdateYouTubeContentEmbedding updates the embedding column for a YouTube content record
func UpdateYouTubeContentEmbedding(youtubeID string, embedding []float32) error {
	if youtubeID == "" {
		return fmt.Errorf("youtube_id is required")
	}

	// Convert []float32 to PostgreSQL vector format
	// pgvector expects the vector as a string like "[0.1,0.2,0.3,...]"
	embeddingStr := "["
	for i, val := range embedding {
		if i > 0 {
			embeddingStr += ","
		}
		embeddingStr += fmt.Sprintf("%.10f", val)
	}
	embeddingStr += "]"

	// Use pgvector's format: cast string to vector type
	_, err := db.DB.Exec(`
		UPDATE youtube_content 
		SET embedding = $1::vector, updated_at = NOW()
		WHERE youtube_id = $2
	`, embeddingStr, youtubeID)

	return err
}

// SearchYouTubeContentByEmbedding searches for YouTube content using vector similarity.
// Returns up to limit results ordered by similarity (cosine distance).
// excludeYouTubeIDs optionally filters out any rows whose youtube_id matches the provided list.
func SearchYouTubeContentByEmbedding(queryEmbedding []float32, limit int, excludeYouTubeIDs []string) ([]*YouTubeContent, error) {
	if len(queryEmbedding) == 0 {
		return nil, fmt.Errorf("query embedding is required")
	}
	if limit <= 0 {
		limit = 10 // default limit
	}
	if limit > 50 {
		limit = 50 // max limit
	}

	// Convert []float32 to PostgreSQL vector format
	embeddingStr := "["
	for i, val := range queryEmbedding {
		if i > 0 {
			embeddingStr += ","
		}
		embeddingStr += fmt.Sprintf("%.10f", val)
	}
	embeddingStr += "]"

	// Use pgvector's cosine distance operator (<->) for similarity search.
	rows, err := db.DB.Query(`
		SELECT id, title, prog_id, prog_name, prog_date, speakers, topics, notes,
		       transcript, description, youtube_id, scripture, respond, prayer, keywords,
		       created_at, updated_at
		FROM youtube_content
		WHERE embedding IS NOT NULL
			AND (
				COALESCE(array_length($2::text[], 1), 0) = 0
				OR youtube_id IS NULL
				OR NOT (youtube_id = ANY($2::text[]))
			)
		ORDER BY embedding <-> $1::vector
		LIMIT $3
	`, embeddingStr, pq.Array(excludeYouTubeIDs), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*YouTubeContent
	for rows.Next() {
		var content YouTubeContent
		var title, progID, progName, notes, transcript, description, youtubeIDScan, respond, prayer sql.NullString
		var progDateArrayScan pq.StringArray
		var speakers, topics, scripture, keywords pq.StringArray

		err := rows.Scan(
			&content.ID,
			&title,
			&progID,
			&progName,
			&progDateArrayScan,
			&speakers,
			&topics,
			&notes,
			&transcript,
			&description,
			&youtubeIDScan,
			&scripture,
			&respond,
			&prayer,
			&keywords,
			&content.CreatedAt,
			&content.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		if title.Valid {
			content.Title = &title.String
		}
		if progID.Valid {
			content.ProgID = &progID.String
		}
		if progName.Valid {
			content.ProgName = &progName.String
		}
		// Convert string array back to []time.Time
		if len(progDateArrayScan) > 0 {
			content.ProgDate = make([]time.Time, 0, len(progDateArrayScan))
			for _, dateStr := range progDateArrayScan {
				if parsedDate, err := time.Parse("2006-01-02", dateStr); err == nil {
					content.ProgDate = append(content.ProgDate, parsedDate)
				}
			}
		}
		content.Speakers = []string(speakers)
		content.Topics = []string(topics)
		if notes.Valid {
			content.Notes = &notes.String
		}
		if transcript.Valid {
			content.Transcript = &transcript.String
		}
		if description.Valid {
			content.Description = &description.String
		}
		if youtubeIDScan.Valid {
			content.YouTubeID = &youtubeIDScan.String
		}
		content.Scripture = []string(scripture)
		if respond.Valid {
			content.Respond = &respond.String
		}
		if prayer.Valid {
			content.Prayer = &prayer.String
		}
		content.Keywords = []string(keywords)

		results = append(results, &content)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return results, nil
}
