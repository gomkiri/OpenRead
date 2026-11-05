package progress_test

import (
	"database/sql"
	"math"
	"path/filepath"
	"testing"

	"openread/internal/db"
	"openread/internal/progress"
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

// seedUserAndBook inserts one user and one book so progress rows satisfy the
// foreign key constraints.
func seedUserAndBook(t *testing.T, conn *sql.DB) (userID, bookID int64) {
	t.Helper()
	if _, err := conn.Exec(
		`INSERT INTO users(id, username, password_hash) VALUES(7, 'reader', 'hash')`,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := conn.Exec(
		`INSERT INTO books(id, title, file_path) VALUES(11, 'Test Book', '/tmp/book.epub')`,
	); err != nil {
		t.Fatalf("insert book: %v", err)
	}
	return 7, 11
}

func TestGetWithoutRowReturnsZero(t *testing.T) {
	conn := newAppDB(t)
	userID, bookID := seedUserAndBook(t, conn)

	got, err := progress.Get(conn, userID, bookID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != (progress.Progress{}) {
		t.Fatalf("Get missing row = %+v, want zero value", got)
	}
}

func TestSetGetAndClamp(t *testing.T) {
	conn := newAppDB(t)
	userID, bookID := seedUserAndBook(t, conn)

	// First Set inserts the row.
	want := progress.Progress{ChapterIdx: 2, SentenceIdx: 5, Percent: 0.42}
	if err := progress.Set(conn, userID, bookID, want); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := progress.Get(conn, userID, bookID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ChapterIdx != want.ChapterIdx || got.SentenceIdx != want.SentenceIdx ||
		math.Abs(got.Percent-want.Percent) > 1e-9 {
		t.Fatalf("Get after Set = %+v, want %+v", got, want)
	}

	// A second Set updates the existing row (UPSERT).
	want = progress.Progress{ChapterIdx: 3, SentenceIdx: 9, Percent: 0.8}
	if err := progress.Set(conn, userID, bookID, want); err != nil {
		t.Fatalf("Set update: %v", err)
	}
	got, err = progress.Get(conn, userID, bookID)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if got.ChapterIdx != want.ChapterIdx || got.SentenceIdx != want.SentenceIdx ||
		math.Abs(got.Percent-want.Percent) > 1e-9 {
		t.Fatalf("Get after second Set = %+v, want %+v", got, want)
	}
}

func TestClamp(t *testing.T) {
	cases := []struct {
		name         string
		in           progress.Progress
		chapterCount int
		want         progress.Progress
	}{
		{
			name:         "chapter above range clamps to last",
			in:           progress.Progress{ChapterIdx: 9999, SentenceIdx: 3, Percent: 0.5},
			chapterCount: 10,
			want:         progress.Progress{ChapterIdx: 9, SentenceIdx: 3, Percent: 0.5},
		},
		{
			name:         "negative chapter clamps to zero",
			in:           progress.Progress{ChapterIdx: -4, SentenceIdx: 3, Percent: 0.5},
			chapterCount: 10,
			want:         progress.Progress{ChapterIdx: 0, SentenceIdx: 3, Percent: 0.5},
		},
		{
			name:         "negative sentence clamps to zero",
			in:           progress.Progress{ChapterIdx: 4, SentenceIdx: -2, Percent: 0.5},
			chapterCount: 10,
			want:         progress.Progress{ChapterIdx: 4, SentenceIdx: 0, Percent: 0.5},
		},
		{
			name:         "in-range values unchanged",
			in:           progress.Progress{ChapterIdx: 4, SentenceIdx: 12, Percent: 0.5},
			chapterCount: 10,
			want:         progress.Progress{ChapterIdx: 4, SentenceIdx: 12, Percent: 0.5},
		},
		{
			name:         "non-positive chapter count yields chapter zero",
			in:           progress.Progress{ChapterIdx: 7, SentenceIdx: 2, Percent: 0.5},
			chapterCount: 0,
			want:         progress.Progress{ChapterIdx: 0, SentenceIdx: 2, Percent: 0.5},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := progress.Clamp(tc.in, tc.chapterCount); got != tc.want {
				t.Fatalf("Clamp(%+v, %d) = %+v, want %+v", tc.in, tc.chapterCount, got, tc.want)
			}
		})
	}
}
