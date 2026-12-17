package preferences_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"openread/internal/db"
	"openread/internal/preferences"
)

// newTestDB opens a fresh application database in a temp dir.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// newUser inserts a reader row and returns its id. The preferences table
// has a foreign key to users(id) and the database runs with foreign keys
// enforced, so a preferences row can only reference a real user.
func newUser(t *testing.T, conn *sql.DB) int64 {
	t.Helper()
	res, err := conn.Exec(`INSERT INTO users(username, password_hash, role) VALUES(?, 'x', 'reader')`,
		fmt.Sprintf("u%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestGetReturnsDefaultsWhenNoRow(t *testing.T) {
	db := newTestDB(t)
	uid := newUser(t, db)
	got, err := preferences.Get(db, uid)
	if err != nil {
		t.Fatal(err)
	}
	want := preferences.Default()
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSetThenGetRoundTrips(t *testing.T) {
	db := newTestDB(t)
	uid := newUser(t, db)
	want := preferences.Preferences{
		FontSize: 22, LineHeight: 2.0, ParaGap: 1.4,
		PageWidth: 48, Theme: "dark", Level: "cet6",
	}
	if err := preferences.Set(db, uid, want); err != nil {
		t.Fatal(err)
	}
	got, err := preferences.Get(db, uid)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSetOverwritesPreviousRow(t *testing.T) {
	db := newTestDB(t)
	uid := newUser(t, db)
	if err := preferences.Set(db, uid, preferences.Default()); err != nil {
		t.Fatal(err)
	}
	second := preferences.Default()
	second.FontSize = 28
	if err := preferences.Set(db, uid, second); err != nil {
		t.Fatal(err)
	}
	got, _ := preferences.Get(db, uid)
	if got.FontSize != 28 {
		t.Fatalf("font size = %d, want 28", got.FontSize)
	}
}

func TestSetIsPerUser(t *testing.T) {
	db := newTestDB(t)
	uidA := newUser(t, db)
	uidB := newUser(t, db)
	a := preferences.Default()
	a.FontSize = 20
	if err := preferences.Set(db, uidA, a); err != nil {
		t.Fatal(err)
	}
	b := preferences.Default()
	b.FontSize = 14
	if err := preferences.Set(db, uidB, b); err != nil {
		t.Fatal(err)
	}
	got1, _ := preferences.Get(db, uidA)
	got2, _ := preferences.Get(db, uidB)
	if got1.FontSize != 20 || got2.FontSize != 14 {
		t.Fatalf("users leaked prefs: %d %d", got1.FontSize, got2.FontSize)
	}
}
