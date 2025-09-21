package db

import (
	"database/sql"
	"fmt"
	"os"
	"sync"

	_ "github.com/mattn/go-sqlite3"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
)

var (
	DB     *sql.DB
	DbLock sync.Mutex
)

// InitializeDB opens the database and applies migrations
func InitializeDB(dbPath string) (*sql.DB, error) {
	// Open database with Write-Ahead Logging enabled
	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_fk=ON")
	if err != nil {
		return nil, err
	}

	// Ensure schema is loaded
	err = applySchema(db)
	if err != nil {
		return nil, err
	}

	logging.Logger().Info("database initialised")
	return db, nil
}

// OpenReadDB opens the SQLite database in read-only mode.
func OpenReadDB(dbPath string) (*sql.DB, error) {
	// Open database with Write-Ahead Logging enabled in read-only mode
	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_fk=ON&?_mode=ro")
	if err != nil {
		return nil, err
	}
	// Verify the connection
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to verify database connection: %w", err)
	}
	return db, nil
}

// applySchema ensures the database schema is applied correctly
func applySchema(db *sql.DB) error {
	schemaFile := "internal/db/schema.sql"

	// Read schema.sql
	schema, err := os.ReadFile(schemaFile)
	if err != nil {
		config.LogDebug("Failed to read schema file: %v", err)
		return err
	}

	// Execute the schema commands
	_, err = db.Exec(string(schema))
	if err != nil {
		config.LogDebug("Failed to execute schema: %v", err)
		return err
	}

	return nil
}
