// Package progress stores and retrieves per-user, per-book reading position.
package progress

import (
	"database/sql"
	"fmt"
)

// Progress is a reading position: the chapter and sentence anchor plus the
// overall fraction of the book read.
type Progress struct {
	ChapterIdx, SentenceIdx int
	Percent                 float64
}

// Get returns the reading position for the given user and book. When no
// progress has been recorded yet it returns the zero Progress and a nil error.
func Get(db *sql.DB, userID, bookID int64) (Progress, error) {
	return get(db.QueryRow(`SELECT chapter_idx, sentence_idx, percent FROM progress WHERE user_id = ? AND book_id = ?`, userID, bookID))
}

func GetLocal(db *sql.DB, bookID int64) (Progress, error) {
	return get(db.QueryRow(`SELECT chapter_idx, sentence_idx, percent FROM progress WHERE book_id = ?`, bookID))
}

func get(row *sql.Row) (Progress, error) {
	var p Progress
	err := row.Scan(&p.ChapterIdx, &p.SentenceIdx, &p.Percent)
	if err == sql.ErrNoRows {
		return Progress{}, nil
	}
	if err != nil {
		return Progress{}, fmt.Errorf("get progress: %w", err)
	}
	return p, nil
}

func SetLocal(db *sql.DB, bookID int64, p Progress) error {
	_, err := db.Exec(`INSERT INTO progress(book_id, chapter_idx, sentence_idx, percent)
		VALUES (?, ?, ?, ?) ON CONFLICT(book_id) DO UPDATE SET
		chapter_idx = excluded.chapter_idx, sentence_idx = excluded.sentence_idx,
		percent = excluded.percent, updated_at = datetime('now')`,
		bookID, p.ChapterIdx, p.SentenceIdx, p.Percent)
	if err != nil {
		return fmt.Errorf("set progress: %w", err)
	}
	return nil
}

// Set stores the reading position, inserting it on first use and updating it
// thereafter.
func Set(db *sql.DB, userID, bookID int64, p Progress) error {
	_, err := db.Exec(
		`INSERT INTO progress(user_id, book_id, chapter_idx, sentence_idx, percent)
		 VALUES(?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, book_id) DO UPDATE SET
		   chapter_idx = excluded.chapter_idx,
		   sentence_idx = excluded.sentence_idx,
		   percent = excluded.percent,
		   updated_at = datetime('now')`,
		userID, bookID, p.ChapterIdx, p.SentenceIdx, p.Percent,
	)
	if err != nil {
		return fmt.Errorf("set progress: %w", err)
	}
	return nil
}

// Clamp constrains a reading position to a book with chapterCount chapters:
// the chapter index is clamped into [0, chapterCount-1] (or forced to 0 when
// chapterCount <= 0) and the sentence index to >= 0. Percent is left as-is.
func Clamp(p Progress, chapterCount int) Progress {
	if chapterCount <= 0 {
		p.ChapterIdx = 0
	} else {
		if p.ChapterIdx < 0 {
			p.ChapterIdx = 0
		}
		if p.ChapterIdx > chapterCount-1 {
			p.ChapterIdx = chapterCount - 1
		}
	}
	if p.SentenceIdx < 0 {
		p.SentenceIdx = 0
	}
	return p
}
