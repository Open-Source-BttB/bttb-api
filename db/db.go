package db

import (
	"database/sql"
	"fmt"
	"os"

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

	// It's not appropriate to defer DB.Close() here,
	// because the database must remain open for the life of the application.
	// Defer close is appropriate when this function is short-lived or in CLI tools.
	// runMigrations()
}

// func runMigrations() {
// 	migrationsPath := os.Getenv("DB_MIGRATIONS_PATH")
// 	if migrationsPath == "" {
// 		migrationsPath = "file://db/migrations"
// 	}
// 	m, err := migrate.New(migrationsPath, getDbUrl())
// 	if err != nil {
// 		panic("Could not initialize migrations: " + err.Error())
// 	}
// 	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
// 		panic("Could not apply migrations: " + err.Error())
// 	}
// }
