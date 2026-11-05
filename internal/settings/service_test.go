package settings_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"openread/internal/db"
	"openread/internal/settings"
)

// newAppDB opens a fresh application database with the embedded schema.
func newAppDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open app db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestGetUnsetKey(t *testing.T) {
	conn := newAppDB(t)

	got, ok := settings.Get(conn, settings.KeyDeepSeek)
	if ok {
		t.Fatalf("Get(unset) ok = true, want false")
	}
	if got != "" {
		t.Fatalf("Get(unset) = %q, want empty string", got)
	}
}

func TestSetGet(t *testing.T) {
	conn := newAppDB(t)

	want := "sk-test-123"
	if err := settings.Set(conn, settings.KeyDeepSeek, want); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, ok := settings.Get(conn, settings.KeyDeepSeek)
	if !ok {
		t.Fatalf("Get after Set ok = false, want true")
	}
	if got != want {
		t.Fatalf("Get after Set = %q, want %q", got, want)
	}
}

func TestSetOverwrites(t *testing.T) {
	conn := newAppDB(t)

	if err := settings.Set(conn, settings.KeyVolcSecret, "first"); err != nil {
		t.Fatalf("Set first: %v", err)
	}
	if err := settings.Set(conn, settings.KeyVolcSecret, "second"); err != nil {
		t.Fatalf("Set second: %v", err)
	}
	got, ok := settings.Get(conn, settings.KeyVolcSecret)
	if !ok {
		t.Fatalf("Get after overwrite ok = false, want true")
	}
	if got != "second" {
		t.Fatalf("Get after overwrite = %q, want %q", got, "second")
	}
}

func TestKeyConstants(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"KeyDeepSeek", settings.KeyDeepSeek, "deepseek_api_key"},
		{"KeyVolcAccess", settings.KeyVolcAccess, "volc_access_key"},
		{"KeyVolcSecret", settings.KeyVolcSecret, "volc_secret_key"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
