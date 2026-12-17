package preferences_test

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"

	"openread/internal/db"
	"openread/internal/preferences"
)

// userSeq makes each generated username unique within a test binary.
var userSeq atomic.Int64

// newAppDB opens a fresh application database in a temp dir.
func newAppDB(t *testing.T) *sql.DB {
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
	name := fmt.Sprintf("u%d", userSeq.Add(1))
	res, err := conn.Exec(`INSERT INTO users(username, password_hash, role) VALUES(?, 'x', 'reader')`, name)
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
	conn := newAppDB(t)
	uid := newUser(t, conn)
	got, err := preferences.Get(conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	// Literal values, not preferences.Default(): this pins the numbers so the
	// schema.sql DEFAULT clauses and Default() cannot drift apart.
	want := preferences.Preferences{
		FontSize: 17, LineHeight: 1.85, ParaGap: 1.0,
		PageWidth: 42.0, Theme: "light", Level: "cet4",
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSetThenGetRoundTrips(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	want := preferences.Preferences{
		FontSize: 22, LineHeight: 2.0, ParaGap: 1.4,
		PageWidth: 48, Theme: "dark", Level: "cet6",
	}
	if err := preferences.Set(conn, uid, want); err != nil {
		t.Fatal(err)
	}
	got, err := preferences.Get(conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSetOverwritesPreviousRow(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	if err := preferences.Set(conn, uid, preferences.Default()); err != nil {
		t.Fatal(err)
	}
	// Every column differs from the default, so a forgotten column in the
	// upsert's DO UPDATE SET would show up here.
	second := preferences.Preferences{
		FontSize: 28, LineHeight: 2.2, ParaGap: 0.5,
		PageWidth: 52, Theme: "sepia", Level: "gre",
	}
	if err := preferences.Set(conn, uid, second); err != nil {
		t.Fatal(err)
	}
	got, err := preferences.Get(conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	if got != second {
		t.Fatalf("got %+v, want %+v", got, second)
	}
}

func TestSetIsPerUser(t *testing.T) {
	conn := newAppDB(t)
	uidA := newUser(t, conn)
	uidB := newUser(t, conn)
	a := preferences.Default()
	a.FontSize = 20
	if err := preferences.Set(conn, uidA, a); err != nil {
		t.Fatal(err)
	}
	b := preferences.Default()
	b.FontSize = 14
	if err := preferences.Set(conn, uidB, b); err != nil {
		t.Fatal(err)
	}
	got1, err := preferences.Get(conn, uidA)
	if err != nil {
		t.Fatal(err)
	}
	got2, err := preferences.Get(conn, uidB)
	if err != nil {
		t.Fatal(err)
	}
	if got1.FontSize != 20 || got2.FontSize != 14 {
		t.Fatalf("users leaked prefs: %d %d", got1.FontSize, got2.FontSize)
	}
}

func TestDefaultValuesAreExact(t *testing.T) {
	// The defaults live in two places: the schema.sql DEFAULT clauses and
	// preferences.Default(). This test pins Default() against literals;
	// TestSchemaDefaultsMatchGoDefaults pins the schema's clauses against the
	// same literals, so neither can drift.
	want := preferences.Preferences{
		FontSize: 17, LineHeight: 1.85, ParaGap: 1.0,
		PageWidth: 42.0, Theme: "light", Level: "cet4",
	}
	if got := preferences.Default(); got != want {
		t.Fatalf("Default() = %+v, want %+v", got, want)
	}
}

func TestSchemaDefaultsMatchGoDefaults(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	// Insert only user_id so the schema's DEFAULT clauses fill in the rest.
	if _, err := conn.Exec(`INSERT INTO preferences(user_id) VALUES(?)`, uid); err != nil {
		t.Fatal(err)
	}
	got, err := preferences.Get(conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	want := preferences.Preferences{
		FontSize: 17, LineHeight: 1.85, ParaGap: 1.0,
		PageWidth: 42.0, Theme: "light", Level: "cet4",
	}
	if got != want {
		t.Fatalf("schema defaults = %+v, want %+v", got, want)
	}
}

func TestSetRejectsInvalidTheme(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	p := preferences.Default()
	p.Theme = "rainbow"
	err := preferences.Set(conn, uid, p)
	if !errors.Is(err, preferences.ErrInvalidTheme) {
		t.Fatalf("err = %v, want ErrInvalidTheme", err)
	}
	// The rejected value must not have been stored.
	got, err := preferences.Get(conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "light" {
		t.Fatalf("theme = %q, want the default light", got.Theme)
	}
}

func TestSetRejectsInvalidLevel(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	p := preferences.Default()
	p.Level = "banana"
	err := preferences.Set(conn, uid, p)
	if !errors.Is(err, preferences.ErrInvalidLevel) {
		t.Fatalf("err = %v, want ErrInvalidLevel", err)
	}
}

func TestSetRejectsOutOfRangeValues(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	cases := []struct {
		name string
		mod  func(*preferences.Preferences)
	}{
		{"font size too small", func(p *preferences.Preferences) { p.FontSize = 13 }},
		{"font size too large", func(p *preferences.Preferences) { p.FontSize = 29 }},
		{"line height too small", func(p *preferences.Preferences) { p.LineHeight = 1.4 }},
		{"line height too large", func(p *preferences.Preferences) { p.LineHeight = 2.3 }},
		{"para gap too small", func(p *preferences.Preferences) { p.ParaGap = 0.4 }},
		{"para gap too large", func(p *preferences.Preferences) { p.ParaGap = 1.6 }},
		{"page width too small", func(p *preferences.Preferences) { p.PageWidth = 31 }},
		{"page width too large", func(p *preferences.Preferences) { p.PageWidth = 53 }},
	}
	for _, c := range cases {
		p := preferences.Default()
		c.mod(&p)
		err := preferences.Set(conn, uid, p)
		if !errors.Is(err, preferences.ErrInvalidRange) {
			t.Errorf("%s: err = %v, want ErrInvalidRange", c.name, err)
		}
	}
}

func TestSetAcceptsBoundaryValues(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	p := preferences.Preferences{
		FontSize: 14, LineHeight: 1.5, ParaGap: 0.5,
		PageWidth: 32, Theme: "dark", Level: "gre",
	}
	if err := preferences.Set(conn, uid, p); err != nil {
		t.Fatalf("boundary values rejected: %v", err)
	}
	got, err := preferences.Get(conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	if got != p {
		t.Fatalf("got %+v, want %+v", got, p)
	}
}

func TestGetDegradesInvalidRowToDefaults(t *testing.T) {
	conn := newAppDB(t)
	uid := newUser(t, conn)
	// Write an invalid row directly, bypassing Set's validation.
	if _, err := conn.Exec(
		`INSERT INTO preferences(user_id, font_size, line_height, para_gap, page_width, theme, level)
		 VALUES(?, 999, 1.85, 1.0, 42.0, 'rainbow', 'banana')`, uid); err != nil {
		t.Fatal(err)
	}
	got, err := preferences.Get(conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	// Literal values, not preferences.Default(), so the assertion is not
	// tautological.
	want := preferences.Preferences{
		FontSize: 17, LineHeight: 1.85, ParaGap: 1.0,
		PageWidth: 42.0, Theme: "light", Level: "cet4",
	}
	if got != want {
		t.Fatalf("got %+v, want the defaults", got)
	}
}

func TestValidateReportsSentinelErrors(t *testing.T) {
	if err := preferences.Validate(preferences.Default()); err != nil {
		t.Fatalf("Default() rejected by Validate: %v", err)
	}
	p := preferences.Default()
	p.Theme = "neon"
	if err := preferences.Validate(p); !errors.Is(err, preferences.ErrInvalidTheme) {
		t.Fatalf("err = %v, want ErrInvalidTheme", err)
	}
	p = preferences.Default()
	p.Level = "zzz"
	if err := preferences.Validate(p); !errors.Is(err, preferences.ErrInvalidLevel) {
		t.Fatalf("err = %v, want ErrInvalidLevel", err)
	}
	p = preferences.Default()
	p.PageWidth = 0
	if err := preferences.Validate(p); !errors.Is(err, preferences.ErrInvalidRange) {
		t.Fatalf("err = %v, want ErrInvalidRange", err)
	}
}
