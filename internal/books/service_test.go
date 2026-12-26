package books_test

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"openread/internal/books"
	"openread/internal/db"
	"openread/internal/ecdict"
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

// newECDict builds a temporary ECDICT-style SQLite database with a single
// known word, "truth" -> "gk".
func newECDict(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ecdict.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open ecdict db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	if _, err := conn.Exec(`CREATE TABLE stardict (
		id INTEGER PRIMARY KEY,
		word TEXT,
		phonetic TEXT,
		translation TEXT,
		tag TEXT,
		exchange TEXT
	)`); err != nil {
		t.Fatalf("create stardict: %v", err)
	}
	if _, err := conn.Exec(
		`INSERT INTO stardict(word, phonetic, translation, tag, exchange)
		 VALUES(?, ?, ?, ?, ?)`,
		"truth", "truːθ", "n. 真相", "gk", "",
	); err != nil {
		t.Fatalf("insert stardict: %v", err)
	}
	return path
}

// importedAppDB returns an app DB whose ECDICT data resolves "truth" -> "gk".
func importedAppDB(t *testing.T) *sql.DB {
	t.Helper()
	appDB := newAppDB(t)
	if err := ecdict.Import(appDB, newECDict(t)); err != nil {
		t.Fatalf("ecdict.Import: %v", err)
	}
	return appDB
}

// buildEPUB writes a minimal valid two-chapter EPUB with a cover to a
// temporary file and returns its path. Chapter one contains the word "truth"
// so annotation can resolve it to level "gk".
func buildEPUB(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "book.epub")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create epub file: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	addText := func(name, content string) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	addBytes := func(name string, data []byte) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}

	addText("mimetype", "application/epub+zip")
	addText("META-INF/container.xml", `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)
	addText("OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="bookid" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:title>Test Book</dc:title>
    <dc:creator>Jane Author</dc:creator>
    <dc:identifier id="bookid">urn:uuid:test</dc:identifier>
    <dc:language>en</dc:language>
    <meta name="cover" content="cover-image"/>
  </metadata>
  <manifest>
    <item id="chapter1" href="front/chapter1.xhtml" media-type="application/xhtml+xml"/>
    <item id="chapter2" href="text/chapter two.xhtml" media-type="application/xhtml+xml"/>
    <item id="cover-image" href="cover.jpg" media-type="image/jpeg" properties="cover-image"/>
  </manifest>
  <spine><itemref idref="chapter1"/><itemref idref="chapter2"/></spine>
</package>`)
	addText("OEBPS/front/chapter1.xhtml", `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Chapter One</title></head>
<body><h1>Chapter 1</h1><p>The truth is out there.</p>
  <a href="../text/chapter%20two.xhtml#section%202">Next chapter</a>
  <a href="https://example.org/chapter.xhtml">External link</a>
</body>
</html>`)
	addText("OEBPS/text/chapter two.xhtml", `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Chapter Two</title></head>
<body><h1 id="section 2">Chapter 2</h1><p>Second chapter text.</p></body>
</html>`)
	addBytes("OEBPS/cover.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x01, 0x02, 0x03})

	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return path
}

// buildEPUBNoChapters writes a valid zip/OPF whose spine references only a
// non-XHTML image item, so epub.Parse yields zero readable chapters.
func buildEPUBNoChapters(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "no-chapters.epub")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create epub file: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	addText := func(name, content string) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}

	addText("mimetype", "application/epub+zip")
	addText("META-INF/container.xml", `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)
	addText("OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="bookid" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>No Chapters</dc:title>
    <dc:creator>Jane Author</dc:creator>
  </metadata>
  <manifest>
    <item id="img" href="cover.jpg" media-type="image/jpeg"/>
  </manifest>
  <spine><itemref idref="img"/></spine>
</package>`)

	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return path
}

func TestImportPipeline(t *testing.T) {
	appDB := importedAppDB(t)
	dataDir := t.TempDir()

	id, err := books.Import(appDB, buildEPUB(t), dataDir)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if id == 0 {
		t.Fatal("Import returned zero book id")
	}

	list, err := books.List(appDB)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List length = %d, want 1", len(list))
	}
	if list[0].ID != id {
		t.Errorf("List[0].ID = %d, want %d", list[0].ID, id)
	}
	if list[0].Title != "Test Book" || list[0].Author != "Jane Author" {
		t.Errorf("List[0] = %+v, want title/author from epub", list[0])
	}
	if !list[0].HasCover {
		t.Error("List[0].HasCover = false, want true")
	}

	toc, err := books.TOC(appDB, id)
	if err != nil {
		t.Fatalf("TOC: %v", err)
	}
	if len(toc) != 2 {
		t.Fatalf("TOC length = %d, want 2", len(toc))
	}
	if toc[0].Title != "Chapter One" || toc[1].Title != "Chapter Two" {
		t.Errorf("TOC titles = %q, %q", toc[0].Title, toc[1].Title)
	}

	ch, err := books.Chapter(appDB, id, 0)
	if err != nil {
		t.Fatalf("Chapter: %v", err)
	}
	if ch.Title != "Chapter One" {
		t.Errorf("Chapter title = %q, want %q", ch.Title, "Chapter One")
	}
	if !strings.Contains(ch.HTML, `data-l="gk"`) {
		t.Errorf("Chapter(0).HTML missing data-l=\"gk\" span:\n%s", ch.HTML)
	}
	for _, want := range []string{`href="#section%202" data-reader-chapter="1"`, `href="https://example.org/chapter.xhtml"`} {
		if !strings.Contains(ch.HTML, want) {
			t.Errorf("Chapter(0).HTML missing %s:\n%s", want, ch.HTML)
		}
	}

	cover, err := books.Cover(appDB, id)
	if err != nil {
		t.Fatalf("Cover: %v", err)
	}
	if want := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x01, 0x02, 0x03}; !bytes.Equal(cover, want) {
		t.Errorf("Cover = %v, want %v", cover, want)
	}

	if err := books.Delete(appDB, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	list, err = books.List(appDB)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("List after Delete length = %d, want 0", len(list))
	}
}

func TestImportCorruptEpubRollsBack(t *testing.T) {
	appDB := importedAppDB(t)
	dataDir := t.TempDir()

	corrupt := filepath.Join(t.TempDir(), "corrupt.epub")
	if err := os.WriteFile(corrupt, []byte("this is not a zip archive"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := books.Import(appDB, corrupt, dataDir); err == nil {
		t.Fatal("Import of non-zip epub returned nil error")
	}

	list, err := books.List(appDB)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("List after failed import length = %d, want 0", len(list))
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("ReadDir dataDir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("dataDir has %d leftover files after failed import, want 0", len(entries))
	}
}

func TestImportZeroChapterEpubErrors(t *testing.T) {
	appDB := importedAppDB(t)
	dataDir := t.TempDir()

	if _, err := books.Import(appDB, buildEPUBNoChapters(t), dataDir); err == nil {
		t.Fatal("Import of epub with zero readable chapters returned nil error")
	}

	list, err := books.List(appDB)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("List after zero-chapter import length = %d, want 0", len(list))
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("ReadDir dataDir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("dataDir has %d leftover files after zero-chapter import, want 0", len(entries))
	}
}
