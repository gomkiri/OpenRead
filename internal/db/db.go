// Package db opens the application SQLite database and applies the schema.
package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

//go:embed books.sql
var booksSQL string

//go:embed local.sql
var localSQL string

// Open opens the SQLite database at path, creating parent directories as
// needed, and applies the embedded schema. The schema uses CREATE TABLE IF NOT
// EXISTS, so Open is safe to call on an existing database.
func Open(path string) (*sql.DB, error) {
	return open(path, booksSQL+schemaSQL, false)
}

// OpenLocal opens the standalone reader's database, which has no account tables.
func OpenLocal(path string) (*sql.DB, error) {
	return open(path, booksSQL+localSQL, true)
}

func open(path, schema string, local bool) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	conn, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if local {
		err = migrateLocal(conn, schema)
	} else {
		_, err = conn.Exec(schema)
	}
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return conn, nil
}

func migrateLocal(conn *sql.DB, schema string) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		var tables int
		if err := tx.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type = 'table'`).Scan(&tables); err != nil {
			return err
		}
		if tables != 0 {
			return fmt.Errorf("not a standalone reader database")
		}
		if _, err := tx.Exec(schema + `PRAGMA user_version = 1;`); err != nil {
			return err
		}
	case 1:
	default:
		return fmt.Errorf("unsupported standalone database version %d", version)
	}
	return tx.Commit()
}

// dsn appends driver options: enforce foreign keys (so ON DELETE CASCADE
// works) and wait briefly instead of failing on a locked database.
func dsn(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "_foreign_keys=on&_busy_timeout=5000"
}
