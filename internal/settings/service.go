// Package settings stores admin-configured API keys and other application
// settings as key/value pairs in the settings table. Access control (the
// admin-only restriction) is enforced by the HTTP layer; this package only
// reads and writes the table.
package settings

import (
	"database/sql"
	"fmt"
)

// Well-known settings keys.
const (
	KeyDeepSeek   = "deepseek_api_key"
	KeyVolcAccess = "volc_access_key"
	KeyVolcSecret = "volc_secret_key"
)

// Get returns the value stored under key. The boolean reports whether the key
// was found. The value is a secret, so read failures are deliberately
// indistinguishable from a missing key: both return ("", false) and nothing is
// logged.
func Get(db *sql.DB, key string) (string, bool) {
	var value string
	err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err != nil {
		return "", false
	}
	return value, true
}

// Set stores value under key, inserting it on first use and updating it
// thereafter.
func Set(db *sql.DB, key, value string) error {
	_, err := db.Exec(
		`INSERT INTO settings(key, value) VALUES(?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	if err != nil {
		return fmt.Errorf("set setting %q: %w", key, err)
	}
	return nil
}
