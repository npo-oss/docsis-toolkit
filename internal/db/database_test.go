package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestInitializeDBMigratesInterfaceAlias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "toolkit.db")
	legacy, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`
		CREATE TABLE cmts_if_table (cmts_hostname TEXT, ifIndex INTEGER, ifName TEXT, last_updated INTEGER);
		INSERT INTO cmts_if_table VALUES ('cmts.example.com', 1, 'interface', 1);
	`)
	legacy.Close()
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		writable, err := InitializeDB(path)
		if err != nil {
			t.Fatal(err)
		}
		writable.Close()
	}

	readOnly, err := OpenReadDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()
	var name string
	var alias sql.NullString
	if err := readOnly.QueryRow("SELECT ifName, ifAlias FROM cmts_if_table WHERE ifIndex = 1").Scan(&name, &alias); err != nil {
		t.Fatal(err)
	}
	if name != "interface" || alias.Valid {
		t.Fatalf("unexpected migrated row: %q, alias %v", name, alias)
	}
	if _, err := readOnly.Exec("DELETE FROM cmts_if_table"); err == nil {
		t.Fatal("write succeeded on a read-only database")
	}
}
