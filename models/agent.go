package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

type Agent struct {
	ID            string             `json:"id"`
	CreatorID     *string            `json:"creator_id,omitempty"`
	Name          string             `json:"name"`
	Alias         *string            `json:"alias,omitempty"`
	Description   *string            `json:"description,omitempty"`
	Personality   *string            `json:"personality,omitempty"`
	Intro         *string            `json:"intro,omitempty"`
	IntroOptions  []AgentIntroOption `json:"intro_options,omitempty"`
	IsStock       bool               `json:"is_stock"`
	IsPublic      bool               `json:"is_public"`
	IsMarketplace bool               `json:"is_marketplace"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

type AgentIntroOption struct {
	Text   string `json:"text"`
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
}

// AgentInteraction holds an agent plus the user's last interaction time with that agent.
type AgentInteraction struct {
	Agent
	InteractedAt *time.Time `json:"interacted_at,omitempty"`
}

// Save inserts a new agent and optionally links it to a Survey Monkey survey.
func (a *Agent) Save() error {
	query := `
        INSERT INTO agents (creator_id, name, description, personality, intro, intro_options, is_stock, is_public, is_marketplace)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at
	`

	var creatorIDParam sql.NullString
	if a.CreatorID != nil && *a.CreatorID != "" {
		creatorIDParam = sql.NullString{String: *a.CreatorID, Valid: true}
	}

	var descriptionParam sql.NullString
	if a.Description != nil && *a.Description != "" {
		descriptionParam = sql.NullString{String: *a.Description, Valid: true}
	}

	var personalityParam sql.NullString
	if a.Personality != nil && *a.Personality != "" {
		personalityParam = sql.NullString{String: *a.Personality, Valid: true}
	}

	// Allow saving empty: missing or null intro → store NULL so system default is used
	var introParam sql.NullString
	if a.Intro != nil && strings.TrimSpace(*a.Intro) != "" {
		introParam = sql.NullString{String: strings.TrimSpace(*a.Intro), Valid: true}
	}

	introOptionsParam, err := marshalAgentIntroOptions(a.IntroOptions)
	if err != nil {
		return err
	}

	row := db.DB.QueryRow(query, creatorIDParam, a.Name, descriptionParam, personalityParam, introParam, introOptionsParam, a.IsStock, a.IsPublic, a.IsMarketplace)
	return row.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
}

// Update modifies mutable agent fields
func (a *Agent) Update() error {
	query := `
		UPDATE agents
		SET name = COALESCE($1, name),
			description = $2,
			personality = $3,
            intro = $4,
            intro_options = $5,
            is_stock = COALESCE($6, is_stock),
            is_public = COALESCE($7, is_public),
            is_marketplace = COALESCE($8, is_marketplace),
			updated_at = NOW()
        WHERE id = $9
		RETURNING updated_at
	`

	var nameParam sql.NullString
	if a.Name != "" {
		nameParam = sql.NullString{String: a.Name, Valid: true}
	}

	var descriptionParam sql.NullString
	if a.Description != nil && *a.Description != "" {
		descriptionParam = sql.NullString{String: *a.Description, Valid: true}
	}

	var personalityParam sql.NullString
	if a.Personality != nil && *a.Personality != "" {
		personalityParam = sql.NullString{String: *a.Personality, Valid: true}
	}

	// Allow saving empty: missing or null intro → store NULL so system default is used
	var introParam sql.NullString
	if a.Intro != nil && strings.TrimSpace(*a.Intro) != "" {
		introParam = sql.NullString{String: strings.TrimSpace(*a.Intro), Valid: true}
	}

	introOptionsParam, err := marshalAgentIntroOptions(a.IntroOptions)
	if err != nil {
		return err
	}

	// Allow keeping existing flags when not provided; set Valid=true to update explicitly
	isStockParam := sql.NullBool{Bool: a.IsStock, Valid: true}
	isPublicParam := sql.NullBool{Bool: a.IsPublic, Valid: true}
	isMarketplaceParam := sql.NullBool{Bool: a.IsMarketplace, Valid: true}

	row := db.DB.QueryRow(query, nameParam, descriptionParam, personalityParam, introParam, introOptionsParam, isStockParam, isPublicParam, isMarketplaceParam, a.ID)
	return row.Scan(&a.UpdatedAt)
}

// Delete removes an agent by id
func (a *Agent) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM agents WHERE id = $1`, a.ID)
	return err
}

// GetAgentByID fetches an agent by id (Survey Monkey config is not included; use GET /agents/:id/survey-monkey).
func GetAgentByID(id string) (*Agent, error) {
	row := db.DB.QueryRow(`
        SELECT a.id, a.creator_id, a.name, a.description, a.personality, a.intro, a.intro_options, a.is_stock, a.is_public, a.is_marketplace, a.created_at, a.updated_at, al.alias
		FROM agents a
		LEFT JOIN LATERAL (
		    SELECT alias
		    FROM aliases al
		    WHERE al.entity_id = a.id::text AND al.type = 'agent'
		    ORDER BY al.updated_at DESC
		    LIMIT 1
		) al ON true
		WHERE a.id = $1
		LIMIT 1
	`, id)

	var a Agent
	var creator sql.NullString
	var description sql.NullString
	var personality sql.NullString
	var intro sql.NullString
	var introOptions []byte
	var alias sql.NullString
	if err := row.Scan(&a.ID, &creator, &a.Name, &description, &personality, &intro, &introOptions, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt, &alias); err != nil {
		return nil, err
	}
	if creator.Valid {
		v := creator.String
		a.CreatorID = &v
	}
	if description.Valid {
		v := description.String
		a.Description = &v
	}
	if personality.Valid {
		v := personality.String
		a.Personality = &v
	}
	if intro.Valid {
		v := intro.String
		a.Intro = &v
	}
	if len(introOptions) > 0 {
		_ = json.Unmarshal(introOptions, &a.IntroOptions)
	}
	if alias.Valid {
		v := alias.String
		a.Alias = &v
	}
	return &a, nil
}

// GetAgentInteractionsForUser returns agents the user has interacted with in chat_conversations,
// excluding any agent IDs passed in excludeAgentIDs.
// Results are ordered by most recent interaction first.
func GetAgentInteractionsForUser(userID string, excludeAgentIDs []string) ([]AgentInteraction, error) {
	if userID == "" {
		return nil, nil
	}

	normalizedExclude := make([]string, 0, len(excludeAgentIDs))
	seen := make(map[string]bool)
	for _, id := range excludeAgentIDs {
		if id != "" && !seen[id] {
			seen[id] = true
			normalizedExclude = append(normalizedExclude, id)
		}
	}

	rows, err := db.DB.Query(`
		WITH interacted AS (
			SELECT c.agent_id, MAX(c.updated_at) AS last_interacted_at
			FROM chat_conversations c
			WHERE c.user_id = $1 AND c.agent_id IS NOT NULL
			GROUP BY c.agent_id
		)
		SELECT a.id, a.creator_id, a.name, a.description, a.personality, a.intro, a.intro_options, a.is_stock, a.is_public, a.is_marketplace, a.created_at, a.updated_at, i.last_interacted_at
		FROM interacted i
		JOIN agents a ON a.id = i.agent_id
		WHERE (
			COALESCE(array_length($2::text[], 1), 0) = 0
			OR a.id::text <> ALL($2::text[])
		)
		ORDER BY i.last_interacted_at DESC
	`, userID, pq.Array(normalizedExclude))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []AgentInteraction{}
	for rows.Next() {
		var a Agent
		var creator sql.NullString
		var description sql.NullString
		var personality sql.NullString
		var intro sql.NullString
		var introOptions []byte
		var interactedAt time.Time
		if err := rows.Scan(&a.ID, &creator, &a.Name, &description, &personality, &intro, &introOptions, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt, &interactedAt); err != nil {
			return nil, err
		}
		if creator.Valid {
			v := creator.String
			a.CreatorID = &v
		}
		if description.Valid {
			v := description.String
			a.Description = &v
		}
		if personality.Valid {
			v := personality.String
			a.Personality = &v
		}
		if intro.Valid {
			v := intro.String
			a.Intro = &v
		}
		if len(introOptions) > 0 {
			_ = json.Unmarshal(introOptions, &a.IntroOptions)
		}
		list = append(list, AgentInteraction{
			Agent:        a,
			InteractedAt: &interactedAt,
		})
	}

	return list, rows.Err()
}

// ListAgentsForUser lists stock, public, and user-created agents
func ListAgentsForUser(userID string, limit int) ([]Agent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.DB.Query(`
        SELECT id, creator_id, name, description, personality, intro, intro_options, is_stock, is_public, is_marketplace, created_at, updated_at
		FROM agents
		WHERE is_stock = true OR is_public = true OR creator_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Agent{}
	for rows.Next() {
		var a Agent
		var creator sql.NullString
		var description sql.NullString
		var personality sql.NullString
		var intro sql.NullString
		var introOptions []byte
		if err := rows.Scan(&a.ID, &creator, &a.Name, &description, &personality, &intro, &introOptions, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		if creator.Valid {
			v := creator.String
			a.CreatorID = &v
		}
		if description.Valid {
			v := description.String
			a.Description = &v
		}
		if personality.Valid {
			v := personality.String
			a.Personality = &v
		}
		if intro.Valid {
			v := intro.String
			a.Intro = &v
		}
		if len(introOptions) > 0 {
			_ = json.Unmarshal(introOptions, &a.IntroOptions)
		}
		list = append(list, a)
	}
	return list, nil
}

// DemoAgentAlias is the well-known alias used to designate the demo agent for anonymous trial chat.
const DemoAgentAlias = "demo"

// GetDemoAgent resolves the "demo" alias and returns the referenced agent.
func GetDemoAgent() (*Agent, error) {
	agentID, err := ResolveAlias("agent", DemoAgentAlias)
	if err != nil {
		return nil, err
	}
	return GetAgentByID(agentID)
}

// IsDemoAgent returns true when the given agent ID is the one referenced by the demo alias.
func IsDemoAgent(agentID string) bool {
	resolved, err := ResolveAlias("agent", DemoAgentAlias)
	if err != nil {
		return false
	}
	return resolved == agentID
}

// ListAgentsFiltered lists agents filtered by inclusion flags. If all flags are false,
// callers should prefer ListAgentsForUser.
// includeUnassigned lets elevated roles pull agents with no creator_id.
func ListAgentsFiltered(userID string, includeStock bool, includeMarketplace bool, includeMine bool, includeUnassigned bool, limit int) ([]Agent, error) {
	if limit <= 0 {
		limit = 50
	}

	conditions := []string{}
	args := []any{}
	paramIndex := 1

	// If we're looking for stock or marketplace agents, we must require is_public = TRUE always for these
	if includeStock {
		conditions = append(conditions, "(is_stock = TRUE AND is_public = TRUE)")
	}
	if includeMarketplace {
		conditions = append(conditions, "(is_marketplace = TRUE AND is_public = TRUE)")
	}

	if includeMine {
		conditions = append(conditions, fmt.Sprintf("creator_id = $%d", paramIndex))
		args = append(args, userID)
		paramIndex++
	}

	if includeUnassigned {
		conditions = append(conditions, "creator_id IS NULL")
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE (" + strings.Join(conditions, " OR ") + ")"
	}

	query := fmt.Sprintf(`
        SELECT id, creator_id, name, description, personality, intro, intro_options, is_stock, is_public, is_marketplace, created_at, updated_at
        FROM agents
        %s
        ORDER BY created_at DESC
        LIMIT $%d
    `, whereClause, paramIndex)

	args = append(args, limit)

	rows, err := db.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Agent{}
	for rows.Next() {
		var a Agent
		var creator sql.NullString
		var description sql.NullString
		var personality sql.NullString
		var intro sql.NullString
		var introOptions []byte
		if err := rows.Scan(&a.ID, &creator, &a.Name, &description, &personality, &intro, &introOptions, &a.IsStock, &a.IsPublic, &a.IsMarketplace, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		if creator.Valid {
			v := creator.String
			a.CreatorID = &v
		}
		if description.Valid {
			v := description.String
			a.Description = &v
		}
		if personality.Valid {
			v := personality.String
			a.Personality = &v
		}
		if intro.Valid {
			v := intro.String
			a.Intro = &v
		}
		if len(introOptions) > 0 {
			_ = json.Unmarshal(introOptions, &a.IntroOptions)
		}
		list = append(list, a)
	}
	return list, nil
}

func marshalAgentIntroOptions(options []AgentIntroOption) (any, error) {
	if options == nil {
		return nil, nil
	}
	payload, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	return payload, nil
}
