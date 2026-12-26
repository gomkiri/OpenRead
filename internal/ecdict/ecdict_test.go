package ecdict_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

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

// newECDict builds a temporary ECDICT-style SQLite database matching the
// real stardict table (without the optional definition column).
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

	const insert = `INSERT INTO stardict(word, phonetic, translation, tag, exchange) VALUES(?, ?, ?, ?, ?)`
	rows := [][5]string{
		{"acknowledge", "ək'nɒlɪdʒ", "v. 承认；确认", "gk cet4 cet6 zk oxford3000",
			"p:acknowledges/d:acknowledged/i:acknowledging/3:acknowledges/r:/t:/s:acknowledgment"},
		{"truth", "truːθ", "n. 真相", "gk", ""},
		{"truths", "", "n. 真相（复数）", "", "0:truth/1:s"},
		{"nearing", "", "v. 接近", "", "0:absent/1:i"},
		{"analyze", "ˈænəlaɪz", "v. 分析", "cet4 ky", "p:analyzes/d:analyzed,analysed/i:analyzing"},
		// Tagged only with levels parseLevels drops, so the stored levels
		// string is empty.
		{"apple", "ˈæpl", "n. 苹果", "zk oxford3000", ""},
	}
	for _, r := range rows {
		if _, err := conn.Exec(insert, r[0], r[1], r[2], r[3], r[4]); err != nil {
			t.Fatalf("insert %q: %v", r[0], err)
		}
	}
	return path
}

func importedFixture(t *testing.T) *sql.DB {
	t.Helper()
	appDB := newAppDB(t)
	if err := ecdict.Import(appDB, newECDict(t)); err != nil {
		t.Fatalf("Import: %v", err)
	}
	return appDB
}

func TestLookupResolvesInflection(t *testing.T) {
	appDB := importedFixture(t)

	wi, ok := ecdict.Lookup(appDB, "acknowledged,") // 带标点 + 变形
	if !ok || wi.Word != "acknowledge" {
		t.Fatalf("resolve failed: %+v ok=%v", wi, ok)
	}
	if len(wi.Levels) != 3 {
		t.Fatalf("levels: %v", wi.Levels)
	}
}

func TestLookupWithoutAllowedLevelsReturnsEmptyNonNilSlice(t *testing.T) {
	appDB := importedFixture(t)

	// Verify the import dropped both tags, leaving the stored levels empty.
	var stored string
	if err := appDB.QueryRow(`SELECT levels FROM words WHERE word = ?`, "apple").Scan(&stored); err != nil {
		t.Fatalf("query levels for apple: %v", err)
	}
	if stored != "" {
		t.Fatalf("stored levels for apple = %q, want empty", stored)
	}

	wi, ok := ecdict.Lookup(appDB, "apple")
	if !ok || wi.Word != "apple" {
		t.Fatalf("lookup apple failed: %+v ok=%v", wi, ok)
	}
	if wi.Levels == nil {
		t.Fatal("Levels is nil; it must be a non-nil empty slice so JSON encodes []")
	}
	if len(wi.Levels) != 0 {
		t.Fatalf("Levels = %v, want empty", wi.Levels)
	}
}

func TestLookupRejectsUnknownWord(t *testing.T) {
	appDB := importedFixture(t)

	wi, ok := ecdict.Lookup(appDB, "nonexistent,")
	if ok {
		t.Fatalf("expected ok=false for unknown word, got %+v", wi)
	}
}

func TestLookupStripsCasePunctuationAndSpace(t *testing.T) {
	appDB := importedFixture(t)

	wi, ok := ecdict.Lookup(appDB, `  "TRUTH!"  `)
	if !ok || wi.Word != "truth" {
		t.Fatalf("lookup with punctuation/case failed: %+v ok=%v", wi, ok)
	}
	if wi.Translation != "n. 真相" {
		t.Fatalf("translation: %q", wi.Translation)
	}
}

func TestImportFiltersLevels(t *testing.T) {
	appDB := importedFixture(t)

	cases := map[string]string{
		"acknowledge": "gk cet4 cet6", // zk and oxford3000 dropped
		"truth":       "gk",
		"analyze":     "cet4 ky",
	}
	for word, want := range cases {
		var got string
		if err := appDB.QueryRow(`SELECT levels FROM words WHERE word = ?`, word).Scan(&got); err != nil {
			t.Fatalf("query levels for %q: %v", word, err)
		}
		if got != want {
			t.Errorf("levels for %q = %q, want %q", word, got, want)
		}
	}
}

func TestImportBuildsLemmaIndex(t *testing.T) {
	appDB := importedFixture(t)

	cases := map[string]string{
		"acknowledge":    "acknowledge", // base maps to itself
		"acknowledged":   "acknowledge",
		"acknowledges":   "acknowledge",
		"acknowledging":  "acknowledge",
		"acknowledgment": "acknowledge",
		"truth":          "truth",
		"truths":         "truth",
		"analyzed":       "analyze",
		"analysed":       "analyze", // comma-separated exchange value
		"analyzing":      "analyze",
	}
	for surface, wantBase := range cases {
		var gotBase string
		if err := appDB.QueryRow(`SELECT base FROM lemma_index WHERE surface = ?`, surface).Scan(&gotBase); err != nil {
			t.Fatalf("query lemma_index for %q: %v", surface, err)
		}
		if gotBase != wantBase {
			t.Errorf("lemma_index[%q] = %q, want %q", surface, gotBase, wantBase)
		}
	}
}

func TestLookupFallsBackToHeadwordWhenOriginalIsMissing(t *testing.T) {
	word, ok := ecdict.Lookup(importedFixture(t), "nearing")
	if !ok || word.Word != "nearing" {
		t.Fatalf("lookup returned %+v, ok = %t", word, ok)
	}
}

func TestImportCopiesDefinitionWhenPresent(t *testing.T) {
	ecdictPath := filepath.Join(t.TempDir(), "ecdict-def.db")
	conn, err := sql.Open("sqlite", ecdictPath)
	if err != nil {
		t.Fatalf("open ecdict db: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`CREATE TABLE stardict (
		id INTEGER PRIMARY KEY, word TEXT, phonetic TEXT, definition TEXT,
		translation TEXT, tag TEXT, exchange TEXT
	)`); err != nil {
		t.Fatalf("create stardict: %v", err)
	}
	if _, err := conn.Exec(
		`INSERT INTO stardict(word, phonetic, definition, translation, tag, exchange)
		 VALUES(?, ?, ?, ?, ?, ?)`,
		"truth", "truːθ", "n. the quality of being true", "n. 真相", "gk", "",
	); err != nil {
		t.Fatalf("insert stardict: %v", err)
	}

	appDB := newAppDB(t)
	if err := ecdict.Import(appDB, ecdictPath); err != nil {
		t.Fatalf("Import: %v", err)
	}
	wi, ok := ecdict.Lookup(appDB, "truth")
	if !ok {
		t.Fatal("lookup truth failed")
	}
	if wi.Definition != "n. the quality of being true" {
		t.Fatalf("definition: %q", wi.Definition)
	}
}

func TestImportMissingSourceErrors(t *testing.T) {
	appDB := newAppDB(t)
	if err := ecdict.Import(appDB, filepath.Join(t.TempDir(), "absent.db")); err == nil {
		t.Fatal("expected error for missing ECDICT database")
	}
}
