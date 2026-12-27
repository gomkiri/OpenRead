// Package books is the book library service: it imports an EPUB into the
// application database (annotating each chapter and materializing the cover
// and source file under dataDir) and exposes the read accessors the HTTP
// layer needs to render the library and reader.
package books

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"openread/internal/annotate"
	"openread/internal/ecdict"
	"openread/internal/epub"
)

// BookMeta is one row of the library listing. HasCover is true when the book
// has a non-empty cover_path.
type BookMeta struct {
	ID       int64
	Title    string
	Author   string
	HasCover bool
}

// ChapterMeta is one entry of a book's table of contents.
type ChapterMeta struct {
	Index int
	Title string
}

// ChapterContent is the span-annotated HTML of a single chapter.
type ChapterContent struct {
	Title string
	HTML  string
}

// Import parses the EPUB at epubPath, annotates every chapter, writes the
// source file and (when present) the cover under dataDir, and inserts the
// book and its chapters in one transaction. It returns the new book id.
//
// Import is all-or-nothing: parsing and annotation happen in memory before
// anything is written, files are created under unique names, and the database
// rows are committed in a single transaction. Any failure cleans up the files
// it created, so a corrupt epub leaves no partial rows and no orphaned files.
func Import(db *sql.DB, epubPath, dataDir string) (int64, error) {
	return ImportWithDictionary(db, db, epubPath, dataDir)
}

// ImportWithDictionary stores the book in db and reads word levels from dictionary.
func ImportWithDictionary(db, dictionary *sql.DB, epubPath, dataDir string) (int64, error) {
	return importBook(context.Background(), db, dictionary, epubPath, dataDir, false)
}

func ImportLocal(ctx context.Context, db, dictionary *sql.DB, epubPath, dataDir string) (int64, error) {
	return importBook(ctx, db, dictionary, epubPath, dataDir, true)
}

func importBook(ctx context.Context, db, dictionary *sql.DB, epubPath, dataDir string, local bool) (int64, error) {
	var book *epub.Book
	var err error
	if local {
		book, err = epub.ParseLocal(ctx, epubPath)
	} else {
		book, err = epub.Parse(epubPath)
	}
	if err != nil {
		return 0, err
	}
	if len(book.Chapters) == 0 {
		return 0, fmt.Errorf("epub has no readable chapters")
	}

	level := func(word string) string {
		if wi, ok := ecdict.Lookup(dictionary, word); ok {
			return strings.Join(wi.Levels, " ")
		}
		return ""
	}

	chapters := make([]ChapterContent, len(book.Chapters))
	annotationBytes := 0
	for i, ch := range book.Chapters {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		html, err := annotate.Annotate(ch.HTML, level)
		if err != nil {
			return 0, fmt.Errorf("annotate chapter %d: %w", i, err)
		}
		chapters[i] = ChapterContent{Title: ch.Title, HTML: html}
		annotationBytes += len(html)
		if local && annotationBytes > 64<<20 {
			return 0, epub.ErrImportLimit
		}
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return 0, fmt.Errorf("create data dir: %w", err)
	}

	var filePath string
	if local {
		filePath, err = moveStagedBook(dataDir, epubPath)
	} else {
		filePath, err = writeTempFile(dataDir, "book-*.epub", epubPath)
	}
	if err != nil {
		return 0, fmt.Errorf("store epub: %w", err)
	}

	var coverPath string
	if book.Cover != nil {
		coverPath, err = writeCover(dataDir, book.Cover)
		if err != nil {
			os.Remove(filePath)
			return 0, fmt.Errorf("store cover: %w", err)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		cleanupFiles(filePath, coverPath)
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	storedFile, storedCover := filePath, coverPath
	if local {
		storedFile = filepath.Base(filePath)
		if coverPath != "" {
			storedCover = filepath.Base(coverPath)
		}
	}
	res, err := tx.Exec(
		`INSERT INTO books (title, author, cover_path, file_path) VALUES (?, ?, ?, ?)`,
		book.Title, book.Author, storedCover, storedFile,
	)
	if err != nil {
		cleanupFiles(filePath, coverPath)
		return 0, fmt.Errorf("insert book: %w", err)
	}
	bookID, err := res.LastInsertId()
	if err != nil {
		cleanupFiles(filePath, coverPath)
		return 0, fmt.Errorf("book id: %w", err)
	}

	for i, ch := range chapters {
		if _, err := tx.Exec(
			`INSERT INTO chapters (book_id, idx, title, html) VALUES (?, ?, ?, ?)`,
			bookID, i, ch.Title, ch.HTML,
		); err != nil {
			cleanupFiles(filePath, coverPath)
			return 0, fmt.Errorf("insert chapter %d: %w", i, err)
		}
	}

	if err := tx.Commit(); err != nil {
		cleanupFiles(filePath, coverPath)
		return 0, fmt.Errorf("commit: %w", err)
	}
	return bookID, nil
}

// List returns the imported books in import order (oldest first).
func List(db *sql.DB) ([]BookMeta, error) {
	rows, err := db.Query(
		`SELECT id, title, author, cover_path FROM books ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("query books: %w", err)
	}
	defer rows.Close()

	var metas []BookMeta
	for rows.Next() {
		var (
			b         BookMeta
			coverPath string
		)
		if err := rows.Scan(&b.ID, &b.Title, &b.Author, &coverPath); err != nil {
			return nil, fmt.Errorf("scan book: %w", err)
		}
		b.HasCover = coverPath != ""
		metas = append(metas, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate books: %w", err)
	}
	return metas, nil
}

// TOC returns the chapters of bookID in spine order.
func TOC(db *sql.DB, bookID int64) ([]ChapterMeta, error) {
	rows, err := db.Query(
		`SELECT idx, title FROM chapters WHERE book_id = ? ORDER BY idx`, bookID,
	)
	if err != nil {
		return nil, fmt.Errorf("query chapters: %w", err)
	}
	defer rows.Close()

	var metas []ChapterMeta
	for rows.Next() {
		var m ChapterMeta
		if err := rows.Scan(&m.Index, &m.Title); err != nil {
			return nil, fmt.Errorf("scan chapter: %w", err)
		}
		metas = append(metas, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chapters: %w", err)
	}
	return metas, nil
}

// Chapter returns the annotated HTML of chapter idx of bookID.
func Chapter(db *sql.DB, bookID int64, idx int) (ChapterContent, error) {
	return ChapterIn(db, "", bookID, idx)
}

func ChapterIn(db *sql.DB, root string, bookID int64, idx int) (ChapterContent, error) {
	var c ChapterContent
	var filePath string
	err := db.QueryRow(
		`SELECT chapters.title, chapters.html, books.file_path
		 FROM chapters JOIN books ON books.id = chapters.book_id
		 WHERE chapters.book_id = ? AND chapters.idx = ?`, bookID, idx,
	).Scan(&c.Title, &c.HTML, &filePath)
	if err != nil {
		return ChapterContent{}, fmt.Errorf("query chapter %d: %w", idx, err)
	}
	filePath, err = resolvePath(root, filePath)
	if err != nil {
		return ChapterContent{}, err
	}
	c.HTML = chapterURLs(c.HTML, filePath, bookID, idx, root != "")
	return c, nil
}

// Cover reads the cover image bytes from disk. It returns nil, nil when the
// book has no cover.
func Cover(db *sql.DB, bookID int64) ([]byte, error) {
	return CoverIn(db, "", bookID)
}

func CoverIn(db *sql.DB, root string, bookID int64) ([]byte, error) {
	var coverPath string
	if err := db.QueryRow(
		`SELECT cover_path FROM books WHERE id = ?`, bookID,
	).Scan(&coverPath); err != nil {
		return nil, fmt.Errorf("query cover path: %w", err)
	}
	if coverPath == "" {
		return nil, nil
	}
	coverPath, err := resolvePath(root, coverPath)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(coverPath)
}

// Delete removes bookID and its chapters, then removes the book's files from
// disk. File removal is best-effort; a missing file is not an error.
func Delete(db *sql.DB, id int64) error {
	return DeleteIn(db, "", id)
}

func DeleteIn(db *sql.DB, root string, id int64) error {
	var filePath, coverPath string
	if err := db.QueryRow(
		`SELECT file_path, cover_path FROM books WHERE id = ?`, id,
	).Scan(&filePath, &coverPath); err != nil {
		return fmt.Errorf("query book files: %w", err)
	}
	filePath, err := resolvePath(root, filePath)
	if err != nil {
		return err
	}
	coverPath, err = resolvePath(root, coverPath)
	if err != nil {
		return err
	}

	if _, err := db.Exec(`DELETE FROM books WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete book: %w", err)
	}

	cleanupFiles(filePath, coverPath)
	return nil
}

// writeTempFile copies the file at src into dataDir under a unique name built
// from pattern (which must contain a "*") and returns the new path.
func writeTempFile(dataDir, pattern, src string) (string, error) {
	source, err := os.Open(src)
	if err != nil {
		return "", fmt.Errorf("open source: %w", err)
	}
	defer source.Close()
	file, err := os.CreateTemp(dataDir, pattern)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(file, source)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		cleanupFiles(file.Name())
		return "", errors.Join(copyErr, closeErr)
	}
	return file.Name(), nil
}

// writeCover writes cover bytes under a unique name in dataDir.
func writeCover(dataDir string, data []byte) (string, error) {
	return writeBytes(dataDir, "cover-*", data)
}

// writeBytes creates a uniquely named file in dataDir, writes data to it and
// returns its path. On any failure the partially written file is removed.
func writeBytes(dataDir, pattern string, data []byte) (string, error) {
	f, err := os.CreateTemp(dataDir, pattern)
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	name := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(name)
		return "", fmt.Errorf("write file: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", fmt.Errorf("close file: %w", err)
	}
	return name, nil
}

// cleanupFiles removes the given files, ignoring any error.
func cleanupFiles(paths ...string) {
	for _, p := range paths {
		if p == "" {
			continue
		}
		os.Remove(p)
	}
}
