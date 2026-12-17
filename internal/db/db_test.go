package db_test

import (
	"path/filepath"
	"testing"

	"openread/internal/db"
)

func TestOpenMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")

	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}

	wantTables := []string{
		"users", "sessions", "settings", "words", "lemma_index",
		"books", "chapters", "progress", "cache", "preferences",
	}
	for _, name := range wantTables {
		var n int
		if err := conn.QueryRow(
			`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, name,
		).Scan(&n); err != nil {
			t.Fatalf("query table %s: %v", name, err)
		}
		if n != 1 {
			t.Errorf("table %q missing", name)
		}
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Opening again must be idempotent (CREATE TABLE IF NOT EXISTS).
	conn2, err := db.Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer conn2.Close()

	var n int
	if err := conn2.QueryRow(
		`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='users'`,
	).Scan(&n); err != nil {
		t.Fatalf("query after reopen: %v", err)
	}
	if n != 1 {
		t.Errorf("users table missing after reopen")
	}
}
