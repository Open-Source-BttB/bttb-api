package db

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/lib/pq"
)

var DB *sql.DB

func getDbUrl() string {
	sslMode := os.Getenv("DB_SSL_MODE")
	if sslMode == "" {
		// In production, default to verify-full
		if os.Getenv("APP_ENV") == "production" {
			sslMode = "require"
		} else {
			// For local development, use disable
			sslMode = "disable"
		}
	}

	dbUrl := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_NAME"),
		sslMode,
	)

	fmt.Println(dbUrl)

	return dbUrl
}

func InitDB() {
	var err error
	DB, err = sql.Open("postgres", getDbUrl())
	if err != nil {
		panic("Could not connect to database: " + err.Error())
	}

	DB.SetMaxIdleConns(5)
	DB.SetMaxOpenConns(10)

	createTables()
}

func createTables() {
	createEventsTable := `
		CREATE TABLE IF NOT EXISTS events (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			description TEXT NOT NULL,
			location VARCHAR(255) NOT NULL,
			date_time TIMESTAMP NOT NULL,
			user_id INTEGER NOT NULL
		)
	`
	_, err := DB.Exec(createEventsTable)
	if err != nil {
		panic("Could not create events table: " + err.Error())
	}

	createEmailHashesTable := `
		CREATE TABLE IF NOT EXISTS email_hashes (
			id SERIAL PRIMARY KEY,
			email VARCHAR(255) NOT NULL,
			hash VARCHAR(255) NOT NULL,
			expires_at TIMESTAMP NOT NULL
		)
	`
	_, err = DB.Exec(createEmailHashesTable)
	if err != nil {
		panic("Could not create email hashes table: " + err.Error())
	}

	createUsersTable := `
		CREATE TABLE IF NOT EXISTS users (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			email VARCHAR(255) NOT NULL UNIQUE,
			first_name VARCHAR(255) NOT NULL,
			last_name VARCHAR(255) NOT NULL,
			age INTEGER,
			sex VARCHAR(10),
			last_login TIMESTAMP,
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW()
		)
	`
	_, err = DB.Exec(createUsersTable)
	if err != nil {
		panic("Could not create users table: " + err.Error())
	}

	createRefreshTokensTable := `
		CREATE TABLE IF NOT EXISTS refresh_tokens (
			id SERIAL PRIMARY KEY,
			user_id UUID NOT NULL REFERENCES users(id),
			token TEXT UNIQUE NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			revoked BOOLEAN DEFAULT FALSE,
			created_at TIMESTAMP DEFAULT NOW()
		)
	`
	_, err = DB.Exec(createRefreshTokensTable)
	if err != nil {
		panic("Could not create refresh tokens table: " + err.Error())
	}

	createChatConversationsTable := `
		CREATE TABLE IF NOT EXISTS chat_conversations (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL,
			agent_id UUID NOT NULL,
			folder_id UUID,
			title TEXT,
			created_at TIMESTAMP DEFAULT now(),
			updated_at TIMESTAMP DEFAULT now()
		)
	`
	_, err = DB.Exec(createChatConversationsTable)
	if err != nil {
		panic("Could not create chat conversations table: " + err.Error())
	}

	createConversationSummariesTable := `
		CREATE TABLE IF NOT EXISTS chat_conversation_summaries (
			id BIGSERIAL PRIMARY KEY,
			conversation_id UUID NOT NULL,
			summary TEXT,		
			created_at TIMESTAMP DEFAULT now(),
			updated_at TIMESTAMP DEFAULT now()
		)
	`
	_, err = DB.Exec(createConversationSummariesTable)
	if err != nil {
		panic("Could not create conversation summaries table: " + err.Error())
	}

	createChatMessagesTable := `
		CREATE TABLE IF NOT EXISTS chat_messages (
			id BIGSERIAL PRIMARY KEY,
			conversation_id UUID NOT NULL REFERENCES chat_conversations(id),
			role VARCHAR(255) NOT NULL,
			content TEXT,
			summarized BOOLEAN DEFAULT FALSE,
			summarized_at TIMESTAMP NULL,
			images JSONB,
			tool_calls JSONB,
			tool_result JSONB,
			metadata JSONB,
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW()
		)
	`
	_, err = DB.Exec(createChatMessagesTable)
	if err != nil {
		panic("Could not create chat messages table: " + err.Error())
	}

}
