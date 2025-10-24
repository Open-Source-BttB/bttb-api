package db

import (
	"database/sql"
	"fmt"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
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
		"5432",
		os.Getenv("DB_NAME"),
		sslMode,
	)

	fmt.Println("dbUrl: ", dbUrl)

	return dbUrl
}

// GetDbURL exposes the connection string builder for reuse by migration/seed commands
func GetDbURL() string {
	return getDbUrl()
}

func InitDB() {
	var err error
	DB, err = sql.Open("postgres", getDbUrl())
	if err != nil {
		panic("Could not connect to database: " + err.Error())
	}

	DB.SetMaxIdleConns(5)
	DB.SetMaxOpenConns(10)

	// runMigrations()
}

func runMigrations() {
	migrationsPath := os.Getenv("DB_MIGRATIONS_PATH")
	if migrationsPath == "" {
		migrationsPath = "file://db/migrations"
	}
	m, err := migrate.New(migrationsPath, getDbUrl())
	if err != nil {
		panic("Could not initialize migrations: " + err.Error())
	}
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		panic("Could not apply migrations: " + err.Error())
	}
}

// func createTables() {
// 	createEventsTable := `
// 		CREATE TABLE IF NOT EXISTS events (
// 			id SERIAL PRIMARY KEY,
// 			name VARCHAR(255) NOT NULL,
// 			description TEXT NOT NULL,
// 			location VARCHAR(255) NOT NULL,
// 			date_time TIMESTAMP NOT NULL,
// 			user_id INTEGER NOT NULL
// 		)
// 	`
// 	_, err := DB.Exec(createEventsTable)
// 	if err != nil {
// 		panic("Could not create events table: " + err.Error())
// 	}

// 	createEmailHashesTable := `
// 		CREATE TABLE IF NOT EXISTS email_hashes (
// 			id SERIAL PRIMARY KEY,
// 			email VARCHAR(255) NOT NULL,
// 			hash VARCHAR(255) NOT NULL,
// 			expires_at TIMESTAMP NOT NULL
// 		)
// 	`
// 	_, err = DB.Exec(createEmailHashesTable)
// 	if err != nil {
// 		panic("Could not create email hashes table: " + err.Error())
// 	}

// 	createUsersTable := `
// 		CREATE TABLE IF NOT EXISTS users (
// 			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
// 			email VARCHAR(255) NOT NULL UNIQUE,
// 			first_name VARCHAR(255) NOT NULL,
// 			last_name VARCHAR(255) NOT NULL,
// 			age INTEGER,
// 			sex VARCHAR(10),
// 			last_login TIMESTAMP,
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createUsersTable)
// 	if err != nil {
// 		panic("Could not create users table: " + err.Error())
// 	}

// 	createRefreshTokensTable := `
// 		CREATE TABLE IF NOT EXISTS refresh_tokens (
// 			id SERIAL PRIMARY KEY,
// 			user_id UUID NOT NULL REFERENCES users(id),
// 			token TEXT UNIQUE NOT NULL,
// 			expires_at TIMESTAMP NOT NULL,
// 			revoked BOOLEAN DEFAULT FALSE,
// 			created_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createRefreshTokensTable)
// 	if err != nil {
// 		panic("Could not create refresh tokens table: " + err.Error())
// 	}

// 	// createChatsTable := `
// 	// 	CREATE TABLE IF NOT EXISTS chats (
// 	// 		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
// 	// 		name VARCHAR(255) NOT NULL,
// 	// 		description TEXT,
// 	// 		created_at TIMESTAMP DEFAULT now(),
// 	// 		updated_at TIMESTAMP DEFAULT now()
// 	// 	)
// 	// `
// 	// _, err = DB.Exec(createChatsTable)
// 	// if err != nil {
// 	// 	panic("Could not create chats table: " + err.Error())
// 	// }

// 	createAgentsTable := `
// 	CREATE TABLE IF NOT EXISTS agents (
// 		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
// 		creator_id UUID NULL REFERENCES users(id),
// 		name VARCHAR(100) NOT NULL,
// 		description TEXT,
// 		personality TEXT,
// 		is_stock BOOLEAN DEFAULT false,
// 		is_public BOOLEAN DEFAULT false,
// 		is_marketplace BOOLEAN DEFAULT false,
// 		created_at TIMESTAMP DEFAULT NOW(),
// 		updated_at TIMESTAMP DEFAULT NOW()
// 	)
// `
// 	_, err = DB.Exec(createAgentsTable)
// 	if err != nil {
// 		panic("Could not create agents table: " + err.Error())
// 	}

// 	createChatFoldersTable := `
// 		CREATE TABLE IF NOT EXISTS chat_folders (
// 			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
// 			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
// 			agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
// 			parent_id UUID REFERENCES chat_folders(id) ON DELETE CASCADE,
// 			name VARCHAR(255) NOT NULL,
// 			created_at TIMESTAMP DEFAULT now(),
// 			updated_at TIMESTAMP DEFAULT now()
// 		)
// 	`
// 	_, err = DB.Exec(createChatFoldersTable)
// 	if err != nil {
// 		panic("Could not create user folders table: " + err.Error())
// 	}

// 	createChatConversationsTable := `
// 		CREATE TABLE IF NOT EXISTS chat_conversations (
// 			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
// 			user_id UUID NOT NULL,
// 			agent_id UUID NOT NULL,
// 			folder_id UUID,
// 			name TEXT,
// 			created_at TIMESTAMP DEFAULT now(),
// 			updated_at TIMESTAMP DEFAULT now()
// 		)
// 	`
// 	_, err = DB.Exec(createChatConversationsTable)
// 	if err != nil {
// 		panic("Could not create chat conversations table: " + err.Error())
// 	}

// 	createConversationSummariesTable := `
// 		CREATE TABLE IF NOT EXISTS chat_conversation_summaries (
// 			id BIGSERIAL PRIMARY KEY,
// 			conversation_id UUID NOT NULL,
// 			summary TEXT,		
// 			created_at TIMESTAMP DEFAULT now(),
// 			updated_at TIMESTAMP DEFAULT now()
// 		)
// 	`
// 	_, err = DB.Exec(createConversationSummariesTable)
// 	if err != nil {
// 		panic("Could not create conversation summaries table: " + err.Error())
// 	}

// 	createChatMessagesTable := `
// 		CREATE TABLE IF NOT EXISTS chat_messages (
// 			id BIGSERIAL PRIMARY KEY,
// 			conversation_id UUID NOT NULL REFERENCES chat_conversations(id),
// 			role VARCHAR(255) NOT NULL,
// 			content TEXT,
// 			summarized BOOLEAN DEFAULT FALSE,
// 			summarized_at TIMESTAMP NULL,
// 			images JSONB,
// 			tool_calls JSONB,
// 			tool_result JSONB,
// 			metadata JSONB,
// 			error TEXT NULL,
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createChatMessagesTable)
// 	if err != nil {
// 		panic("Could not create chat messages table: " + err.Error())
// 	}

// 	createMemoriesTables := `
// 		CREATE TABLE IF NOT EXISTS memories (
// 			id BIGSERIAL PRIMARY KEY,
// 			user_id UUID NOT NULL REFERENCES users(id),
// 			agent_id UUID REFERENCES agents(id),
// 			conversation_id UUID REFERENCES chat_conversations(id),
// 			memory TEXT NOT NULL,
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createMemoriesTables)
// 	if err != nil {
// 		panic("Could not create memories table: " + err.Error())
// 	}

// 	createSurveysTable := `
// 		CREATE TABLE IF NOT EXISTS surveys (
// 			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
// 			name VARCHAR(255) NOT NULL,
// 			description TEXT,
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createSurveysTable)
// 	if err != nil {
// 		panic("Could not create surveys table: " + err.Error())
// 	}

// 	createSurveyQuestionsTable := `
// 		CREATE TABLE IF NOT EXISTS survey_questions (
// 			id SERIAL PRIMARY KEY,
// 			survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
// 			question VARCHAR(255) NOT NULL,
// 			order_index INT NOT NULL DEFAULT 0,
// 			type VARCHAR(50) NOT NULL DEFAULT 'single_choice',
// 			required BOOLEAN NOT NULL DEFAULT FALSE,
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createSurveyQuestionsTable)
// 	if err != nil {
// 		panic("Could not create survey_questions table: " + err.Error())
// 	}

// 	createSurveyQuestionOptionsTable := `
// 		CREATE TABLE IF NOT EXISTS survey_question_options (
// 			id SERIAL PRIMARY KEY,
// 			survey_question_id INT NOT NULL REFERENCES survey_questions(id) ON DELETE CASCADE,
// 			option VARCHAR(255) NOT NULL,
// 			order_index INT NOT NULL DEFAULT 0,
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createSurveyQuestionOptionsTable)
// 	if err != nil {
// 		panic("Could not create survey_question_options table: " + err.Error())
// 	}

// 	createSurveyTakenTable := `
// 		CREATE TABLE IF NOT EXISTS survey_taken (
// 			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
// 			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
// 			survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
// 			started_at TIMESTAMP DEFAULT NOW(),
// 			completed_at TIMESTAMP NULL,
// 			last_answered_question_id INT NULL REFERENCES survey_questions(id) ON DELETE SET NULL,
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW()
// 		)
// 	`
// 	_, err = DB.Exec(createSurveyTakenTable)
// 	if err != nil {
// 		panic("Could not create survey_taken table: " + err.Error())
// 	}

// 	createSurveyTakenAnswersTable := `
// 		CREATE TABLE IF NOT EXISTS survey_taken_answers (
// 			id BIGSERIAL PRIMARY KEY,
// 			survey_taken_id UUID NOT NULL REFERENCES survey_taken(id) ON DELETE CASCADE,
// 			survey_question_id INT NOT NULL REFERENCES survey_questions(id) ON DELETE CASCADE,
// 			survey_question_option_id INT NULL REFERENCES survey_question_options(id) ON DELETE SET NULL,
// 			answer_text TEXT,
// 			answered_at TIMESTAMP DEFAULT NOW(),
// 			created_at TIMESTAMP DEFAULT NOW(),
// 			updated_at TIMESTAMP DEFAULT NOW(),
// 			UNIQUE (survey_taken_id, survey_question_id)
// 		)
// 	`
// 	_, err = DB.Exec(createSurveyTakenAnswersTable)
// 	if err != nil {
// 		panic("Could not create survey_taken_answers table: " + err.Error())
// 	}

// }
