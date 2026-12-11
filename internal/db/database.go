package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"net/url"
	"path/filepath"
	"sync"

	"github.com/npo-oss/docsis-toolkit/internal/logging"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string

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
		_ = db.Close()
		return nil, err
	}

	logging.Logger().Info("database initialised")
	return db, nil
}

// OpenReadDB opens the SQLite database in read-only mode.
func OpenReadDB(dbPath string) (*sql.DB, error) {
	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(absPath), RawQuery: "mode=ro&_fk=ON"}
	db, err := sql.Open("sqlite3", dsn.String())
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
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("apply database schema: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var hasAlias bool
	if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM pragma_table_info('cmts_if_table') WHERE name = 'ifAlias' COLLATE NOCASE)").Scan(&hasAlias); err != nil {
		return fmt.Errorf("check interface table schema: %w", err)
	}
	if !hasAlias {
		if _, err := tx.Exec("ALTER TABLE cmts_if_table ADD COLUMN ifAlias TEXT"); err != nil {
			return fmt.Errorf("add interface alias column: %w", err)
		}
	}
	return tx.Commit()
}
