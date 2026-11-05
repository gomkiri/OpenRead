package epub_test

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"openread/internal/epub"
)

// fixture controls which optional parts of the minimal EPUB are included so
// each title-resolution path can be exercised independently.
type fixture struct {
	includeNav   bool
	includeNCX   bool
	includeCover bool
	multiNav     bool // add landmarks + page-list navs alongside the toc nav
	corruptNav   bool // write a malformed nav.xhtml (requires includeNav)
	corruptNCX   bool // write a malformed toc.ncx (requires includeNCX)
}

// buildEPUB constructs a minimal valid EPUB in memory and writes it to a
// temporary file. Titles are deliberately distinct per source so precedence
// (nav.xhtml > NCX > chapter <title> > basename) can be asserted.
func buildEPUB(t *testing.T, fx fixture) string {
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

	manifest := `<manifest>`
	if fx.includeNCX {
		manifest += `<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>`
	}
	if fx.includeNav {
		manifest += `<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>`
	}
	manifest += `<item id="chapter1" href="chapter1.xhtml" media-type="application/xhtml+xml"/>` +
		`<item id="chapter2" href="chapter2.xhtml" media-type="application/xhtml+xml"/>`
	if fx.includeCover {
		manifest += `<item id="cover-image" href="cover.jpg" media-type="image/jpeg" properties="cover-image"/>`
	}
	manifest += `</manifest>`

	spine := `<spine`
	if fx.includeNCX {
		spine += ` toc="ncx"`
	}
	spine += `><itemref idref="chapter1"/><itemref idref="chapter2"/></spine>`

	addText("OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="bookid" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:title>Test Book</dc:title>
    <dc:creator>Jane Author</dc:creator>
    <dc:identifier id="bookid">urn:uuid:test</dc:identifier>
    <dc:language>en</dc:language>
    <meta name="cover" content="cover-image"/>
  </metadata>
  `+manifest+`
  `+spine+`
</package>`)

	if fx.includeNCX {
		ncx := `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <head><meta name="dtb:uid" content="urn:uuid:test"/></head>
  <docTitle><text>Test Book</text></docTitle>
  <navMap>
    <navPoint id="np1" playOrder="1">
      <navLabel><text>NCX One</text></navLabel>
      <content src="chapter1.xhtml"/>
    </navPoint>
    <navPoint id="np2" playOrder="2">
      <navLabel><text>NCX Two</text></navLabel>
      <content src="chapter2.xhtml"/>
    </navPoint>
  </navMap>
</ncx>`
		if fx.corruptNCX {
			ncx = `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/"><navMap><navPoint>`
		}
		addText("OEBPS/toc.ncx", ncx)
	}

	if fx.includeNav {
		nav := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>Table of Contents</title></head>
<body>
<nav epub:type="toc" id="toc">
  <h1>Contents</h1>
  <ol>
    <li><a href="chapter1.xhtml">Chapter One</a></li>
    <li><a href="chapter2.xhtml">Chapter Two</a></li>
  </ol>
</nav>`
		if fx.multiNav {
			nav += `
<nav epub:type="landmarks" hidden="hidden">
  <ol>
    <li><a epub:type="cover" href="cover.jpg">Cover</a></li>
  </ol>
</nav>
<nav epub:type="page-list" hidden="hidden">
  <ol>
    <li><a href="chapter1.xhtml">3</a></li>
    <li><a href="chapter2.xhtml">5</a></li>
  </ol>
</nav>`
		}
		nav += `
</body>
</html>`
		if fx.corruptNav {
			nav = `<html><body><nav epub:type="toc"><ol><li><a href="chapter1.xhtml">unclosed`
		}
		addText("OEBPS/nav.xhtml", nav)
	}

	addText("OEBPS/chapter1.xhtml", `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Fallback One</title></head>
<body><h1>Chapter 1</h1><p>content of chapter one</p></body>
</html>`)
	addText("OEBPS/chapter2.xhtml", `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Fallback Two</title></head>
<body><h1>Chapter 2</h1><p>content of chapter two</p></body>
</html>`)

	if fx.includeCover {
		addBytes("OEBPS/cover.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x01, 0x02, 0x03})
	}

	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return path
}

func TestParseSpineOrder(t *testing.T) {
	path := buildEPUB(t, fixture{includeNav: true, includeNCX: true, includeCover: true})
	b, err := epub.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if b.Title == "" || len(b.Chapters) != 2 {
		t.Fatalf("got %d chapters", len(b.Chapters))
	}
	if b.Chapters[0].Title == "" {
		t.Fatalf("first chapter missing title")
	}
}

func TestParseMetadataAndOrder(t *testing.T) {
	b, err := epub.Parse(buildEPUB(t, fixture{includeNav: true, includeNCX: true, includeCover: true}))
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "Test Book" {
		t.Errorf("title = %q, want %q", b.Title, "Test Book")
	}
	if b.Author != "Jane Author" {
		t.Errorf("author = %q, want %q", b.Author, "Jane Author")
	}
	if len(b.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(b.Chapters))
	}
	// nav.xhtml must win over both the NCX and the chapter <title>.
	if b.Chapters[0].Title != "Chapter One" {
		t.Errorf("chapters[0].Title = %q, want %q", b.Chapters[0].Title, "Chapter One")
	}
	if b.Chapters[1].Title != "Chapter Two" {
		t.Errorf("chapters[1].Title = %q, want %q", b.Chapters[1].Title, "Chapter Two")
	}
	if !bytes.Contains([]byte(b.Chapters[0].HTML), []byte("content of chapter one")) {
		t.Errorf("chapters[0].HTML missing body text")
	}
	if !bytes.Contains([]byte(b.Chapters[1].HTML), []byte("content of chapter two")) {
		t.Errorf("chapters[1].HTML missing body text")
	}
}

func TestParseCover(t *testing.T) {
	b, err := epub.Parse(buildEPUB(t, fixture{includeNav: true, includeNCX: true, includeCover: true}))
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x01, 0x02, 0x03}
	if !bytes.Equal(b.Cover, want) {
		t.Errorf("cover = %v, want %v", b.Cover, want)
	}
}

func TestParseCoverNilWhenAbsent(t *testing.T) {
	b, err := epub.Parse(buildEPUB(t, fixture{includeNav: true, includeNCX: true, includeCover: false}))
	if err != nil {
		t.Fatal(err)
	}
	if b.Cover != nil {
		t.Errorf("cover = %v, want nil", b.Cover)
	}
}

func TestParseNCXFallback(t *testing.T) {
	b, err := epub.Parse(buildEPUB(t, fixture{includeNav: false, includeNCX: true, includeCover: false}))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(b.Chapters))
	}
	if b.Chapters[0].Title != "NCX One" {
		t.Errorf("chapters[0].Title = %q, want %q", b.Chapters[0].Title, "NCX One")
	}
	if b.Chapters[1].Title != "NCX Two" {
		t.Errorf("chapters[1].Title = %q, want %q", b.Chapters[1].Title, "NCX Two")
	}
}

func TestParseTitleTagFallback(t *testing.T) {
	b, err := epub.Parse(buildEPUB(t, fixture{includeNav: false, includeNCX: false, includeCover: false}))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(b.Chapters))
	}
	if b.Chapters[0].Title != "Fallback One" {
		t.Errorf("chapters[0].Title = %q, want %q", b.Chapters[0].Title, "Fallback One")
	}
	if b.Chapters[1].Title != "Fallback Two" {
		t.Errorf("chapters[1].Title = %q, want %q", b.Chapters[1].Title, "Fallback Two")
	}
}

func TestParseNavIgnoresNonTOCNavs(t *testing.T) {
	b, err := epub.Parse(buildEPUB(t, fixture{includeNav: true, includeNCX: false, includeCover: false, multiNav: true}))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(b.Chapters))
	}
	// The page-list nav anchors to the same files must not overwrite the toc titles.
	if b.Chapters[0].Title != "Chapter One" {
		t.Errorf("chapters[0].Title = %q, want %q", b.Chapters[0].Title, "Chapter One")
	}
	if b.Chapters[1].Title != "Chapter Two" {
		t.Errorf("chapters[1].Title = %q, want %q", b.Chapters[1].Title, "Chapter Two")
	}
}

func TestParseCorruptNavError(t *testing.T) {
	path := buildEPUB(t, fixture{includeNav: true, includeNCX: false, includeCover: false, corruptNav: true})
	if _, err := epub.Parse(path); err == nil {
		t.Fatal("expected error for corrupt nav.xhtml, got nil")
	}
}

func TestParseCorruptNCXError(t *testing.T) {
	path := buildEPUB(t, fixture{includeNav: false, includeNCX: true, includeCover: false, corruptNCX: true})
	if _, err := epub.Parse(path); err == nil {
		t.Fatal("expected error for corrupt toc.ncx, got nil")
	}
}

func TestParseNotZip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-zip.epub")
	if err := os.WriteFile(path, []byte("this is not a zip archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := epub.Parse(path); err == nil {
		t.Fatal("expected error for non-zip input, got nil")
	}
}

func TestParseMissingOPF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.epub")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("mimetype")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("application/epub+zip")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := epub.Parse(path); err == nil {
		t.Fatal("expected error for missing container/OPF, got nil")
	}
}
