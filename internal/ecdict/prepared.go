package ecdict

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// OpenPrepared opens an indexed dictionary from the release bundle without
// copying its data into the application database.
func OpenPrepared(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	sqlitePath := filepath.ToSlash(absolute)
	if filepath.VolumeName(absolute) != "" && sqlitePath[0] != '/' {
		sqlitePath = "/" + sqlitePath
	}
	location := url.URL{Scheme: "file", Path: sqlitePath, RawQuery: "mode=ro"}
	conn, err := sql.Open("sqlite", location.String())
	if err != nil {
		return nil, err
	}
	var ready bool
	err = conn.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM lemma_index JOIN words ON words.word = lemma_index.base
	)`).Scan(&ready)
	if err != nil || !ready {
		conn.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("empty dictionary at %s", path)
	}
	return conn, nil
}
