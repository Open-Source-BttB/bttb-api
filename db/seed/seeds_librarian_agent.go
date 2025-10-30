package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"

	promptlib "bttb/db/seed/librarian"
)

func seedLibrarianAgent(tx *sql.Tx) error {
	agentName := "Librarian"
	agentDesc := "Back to the Bible Librarian agent. Guides users with scripture-focused, trustworthy answers."
	agentPersonality := promptlib.Prompt
	agentAlias := "librarian"
	intro := promptlib.Intro

	// Check if an agent with this name already exists
	var agentID string
	err := tx.QueryRow(`SELECT id FROM agents WHERE name = $1 LIMIT 1`, agentName).Scan(&agentID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	if agentID == "" {
		// Insert new agent (stock + public)
		if err := tx.QueryRow(`
            INSERT INTO agents (creator_id, name, description, personality, intro, is_stock, is_public, is_marketplace)
            VALUES (NULL, $1, $2, $3, $4, TRUE, FALSE, FALSE)
            RETURNING id
        `, agentName, agentDesc, agentPersonality, intro).Scan(&agentID); err != nil {
			return err
		}
		log.Println("Seeded: agent -> created:", agentName)
	} else {
		// Ask whether to replace existing details
		fmt.Printf("Agent '%s' already exists (id=%s). Update description/personality/intro? (y/N): ", agentName, agentID)
		reader := bufio.NewReader(os.Stdin)
		line, _ := reader.ReadString('\n')
		ans := strings.ToLower(strings.TrimSpace(line))
		if ans == "y" || ans == "yes" {
			if _, err := tx.Exec(`
                UPDATE agents
                SET description = $2,
                    personality = $3,
                    intro = $4,
                    updated_at = NOW()
                WHERE id = $1
            `, agentID, agentDesc, agentPersonality, intro); err != nil {
				return err
			}
			log.Println("Seeded: agent -> updated:", agentName)
		} else {
			log.Println("Seeded: agent -> kept existing:", agentName)
		}
	}

	// Upsert alias for this agent
	var aliasRowID int64
	aliasErr := tx.QueryRow(`SELECT id FROM aliases WHERE type = $1 AND alias = $2 LIMIT 1`, "agent", agentAlias).Scan(&aliasRowID)
	switch aliasErr {
	case nil:
		if _, err := tx.Exec(`UPDATE aliases SET entity_id = $1, updated_at = NOW() WHERE id = $2`, agentID, aliasRowID); err != nil {
			return err
		}
	case sql.ErrNoRows:
		if _, err := tx.Exec(`
            INSERT INTO aliases (type, alias, entity_id)
            VALUES ($1, $2, $3)
        `, "agent", agentAlias, agentID); err != nil {
			return err
		}
	default:
		return aliasErr
	}

	return nil
}
