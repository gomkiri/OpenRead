package ecdict

import (
	"database/sql"
	"strings"
	"unicode"
)

// WordInfo is a dictionary entry returned by Lookup.
type WordInfo struct {
	Word        string
	Phonetic    string
	Definition  string
	Translation string
	Levels      []string
}

// Lookup resolves surface to a dictionary entry, following lemma_index so
// inflected forms (e.g. "acknowledged") resolve to their base word. The
// surface is lowercased and stripped of surrounding punctuation. It returns
// ok=false when the word is not in the dictionary.
func Lookup(db *sql.DB, surface string) (WordInfo, bool) {
	key := normalizeSurface(surface)
	if key == "" {
		return WordInfo{}, false
	}

	var base string
	if err := db.QueryRow(
		`SELECT base FROM lemma_index WHERE surface = ?`, key,
	).Scan(&base); err != nil {
		return WordInfo{}, false
	}

	var (
		wi     WordInfo
		levels string
	)
	if err := db.QueryRow(
		`SELECT word, phonetic, definition, translation, levels
		 FROM words WHERE word = ?`, base,
	).Scan(&wi.Word, &wi.Phonetic, &wi.Definition, &wi.Translation, &levels); err != nil {
		return WordInfo{}, false
	}
	// Always a non-nil slice: a nil []string would serialize as JSON null,
	// which contradicts the array type the frontend expects.
	wi.Levels = strings.Fields(levels)
	return wi, true
}

// normalizeSurface lowercases a lookup surface and trims surrounding
// whitespace and punctuation.
func normalizeSurface(surface string) string {
	return strings.TrimFunc(
		strings.ToLower(surface),
		func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) },
	)
}
