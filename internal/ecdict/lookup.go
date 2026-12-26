package ecdict

import (
	"context"
	"database/sql"
	"strings"
	"unicode"
)

// WordInfo is a dictionary entry returned by Lookup.
type WordInfo struct {
	Word          string
	Phonetic      string
	Definition    string
	Translation   string
	Levels        []string
	SuffixRemoved bool
}

// Lookup resolves surface to a dictionary entry, following lemma_index so
// inflected forms (e.g. "acknowledged") resolve to their base word. The
// surface is lowercased and stripped of surrounding punctuation. It returns
// ok=false when the word is not in the dictionary.
func Lookup(db *sql.DB, surface string) (WordInfo, bool) {
	wi, err := lookupKey(context.Background(), db, normalizeSurface(surface))
	return wi, err == nil
}

// LookupReader tries the complete word before using the stem of an unmatched
// 's form. Reader fallbacks are separate from vocabulary annotation.
func LookupReader(ctx context.Context, db *sql.DB, surface string) (WordInfo, error) {
	key := normalizeSurface(surface)
	wi, err := lookupKey(ctx, db, key)
	if err != sql.ErrNoRows {
		return wi, err
	}

	straight := strings.ReplaceAll(key, "’", "'")
	alternate := straight
	if alternate == key {
		alternate = strings.ReplaceAll(key, "'", "’")
	}
	if alternate != key {
		wi, err = lookupKey(ctx, db, alternate)
		if err != sql.ErrNoRows {
			return wi, err
		}
	}

	stem, hasSuffix := strings.CutSuffix(straight, "'s")
	if !hasSuffix || contractionStem(stem) {
		return WordInfo{}, sql.ErrNoRows
	}
	wi, err = lookupKey(ctx, db, stem)
	if err == sql.ErrNoRows && strings.Contains(stem, "'") {
		wi, err = lookupKey(ctx, db, strings.ReplaceAll(stem, "'", "’"))
	}
	wi.SuffixRemoved = err == nil
	return wi, err
}

// These common contractions should never fall back to the stem alone.
func contractionStem(stem string) bool {
	switch stem {
	case "it", "he", "she", "that", "this", "there", "here",
		"what", "who", "where", "when", "why", "how", "which", "let":
		return true
	default:
		return false
	}
}

func lookupKey(ctx context.Context, db *sql.DB, key string) (WordInfo, error) {
	if key == "" {
		return WordInfo{}, sql.ErrNoRows
	}

	var (
		wi     WordInfo
		levels string
	)
	if err := db.QueryRowContext(ctx,
		`SELECT w.word, w.phonetic, w.definition, w.translation, w.levels
		 FROM lemma_index AS l JOIN words AS w
		   ON w.word = COALESCE((SELECT word FROM words WHERE word = l.base), l.surface)
		 WHERE l.surface = ?`, key,
	).Scan(&wi.Word, &wi.Phonetic, &wi.Definition, &wi.Translation, &levels); err != nil {
		return WordInfo{}, err
	}
	// Always a non-nil slice: a nil []string would serialize as JSON null,
	// which contradicts the array type the frontend expects.
	wi.Levels = strings.Fields(levels)
	return wi, nil
}

// normalizeSurface lowercases a lookup surface and trims surrounding
// whitespace and punctuation.
func normalizeSurface(surface string) string {
	return strings.TrimFunc(
		strings.ToLower(surface),
		func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) },
	)
}
