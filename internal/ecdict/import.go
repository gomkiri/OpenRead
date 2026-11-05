// Package ecdict imports the ECDICT stardict database into the application
// database and provides lemmatized word lookup.
package ecdict

import (
	"database/sql"
	"fmt"
	"strings"
)

// allowedLevels is the closed set of vocabulary level tags retained in
// words.levels. ECDICT tags outside this set (e.g. "zk", "oxford3000") are
// dropped during import.
var allowedLevels = map[string]bool{
	"gk":    true,
	"cet4":  true,
	"cet6":  true,
	"ky":    true,
	"toefl": true,
	"ielts": true,
	"gre":   true,
}

// Import reads the stardict table from the ECDICT SQLite database at
// ecdictPath and writes words and lemma_index rows into db.
//
// Every base word is indexed as its own lowercase lemma so direct lookups
// resolve, and the inflected forms listed in the exchange column are indexed
// against the base word. Levels are restricted to allowedLevels.
func Import(db *sql.DB, ecdictPath string) error {
	src, err := sql.Open("sqlite", ecdictPath)
	if err != nil {
		return fmt.Errorf("open ecdict database: %w", err)
	}
	defer src.Close()

	cols, err := sourceColumns(src)
	if err != nil {
		return err
	}
	if !cols["word"] {
		return fmt.Errorf("ecdict database has no stardict.word column")
	}

	query := stardictQuery(cols)
	rows, err := src.Query(query)
	if err != nil {
		return fmt.Errorf("query stardict: %w", err)
	}
	defer rows.Close()

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin import transaction: %w", err)
	}
	defer tx.Rollback()

	wordStmt, err := tx.Prepare(`
		INSERT INTO words (word, phonetic, definition, translation, levels)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(word) DO UPDATE SET
			phonetic = excluded.phonetic,
			definition = excluded.definition,
			translation = excluded.translation,
			levels = excluded.levels`)
	if err != nil {
		return fmt.Errorf("prepare words insert: %w", err)
	}
	defer wordStmt.Close()

	lemmaStmt, err := tx.Prepare(`
		INSERT INTO lemma_index (surface, base)
		VALUES (?, ?)
		ON CONFLICT(surface) DO UPDATE SET base = excluded.base`)
	if err != nil {
		return fmt.Errorf("prepare lemma_index insert: %w", err)
	}
	defer lemmaStmt.Close()

	for rows.Next() {
		var word, phonetic, definition, translation, tag, exchange string
		if err := rows.Scan(&word, &phonetic, &definition, &translation, &tag, &exchange); err != nil {
			return fmt.Errorf("scan stardict row: %w", err)
		}
		word = strings.TrimSpace(word)
		if word == "" {
			continue
		}

		if _, err := wordStmt.Exec(
			word, phonetic, definition, translation, parseLevels(tag),
		); err != nil {
			return fmt.Errorf("insert word %q: %w", word, err)
		}

		base := strings.ToLower(word)
		if err := upsertLemma(lemmaStmt, base, word); err != nil {
			return err
		}
		for _, form := range exchangeForms(exchange) {
			if err := upsertLemma(lemmaStmt, form, word); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate stardict: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit import: %w", err)
	}
	return nil
}

func upsertLemma(stmt *sql.Stmt, surface, base string) error {
	if _, err := stmt.Exec(surface, base); err != nil {
		return fmt.Errorf("index lemma %q -> %q: %w", surface, base, err)
	}
	return nil
}

// sourceColumns reports which columns exist on the stardict table.
func sourceColumns(src *sql.DB) (map[string]bool, error) {
	rows, err := src.Query(`PRAGMA table_info(stardict)`)
	if err != nil {
		return nil, fmt.Errorf("inspect stardict: %w", err)
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var (
			cid          int
			name, typ    string
			notNull, pk  int
			defaultValue sql.NullString
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			return nil, fmt.Errorf("scan stardict columns: %w", err)
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inspect stardict: %w", err)
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("ecdict database has no stardict table")
	}
	return cols, nil
}

// stardictQuery selects the columns Import needs, substituting empty strings
// for optional columns that are absent from the source database.
func stardictQuery(cols map[string]bool) string {
	wanted := []string{"word", "phonetic", "definition", "translation", "tag", "exchange"}
	exprs := make([]string, len(wanted))
	for i, name := range wanted {
		if cols[name] {
			exprs[i] = fmt.Sprintf("COALESCE(%s, '')", name)
		} else {
			exprs[i] = "''"
		}
	}
	return "SELECT " + strings.Join(exprs, ", ") + " FROM stardict"
}

// parseLevels keeps only the supported vocabulary level tags and returns them
// space-separated in their original order.
func parseLevels(tag string) string {
	seen := make(map[string]bool)
	levels := make([]string, 0, 3)
	for _, name := range strings.Fields(tag) {
		if allowedLevels[name] && !seen[name] {
			seen[name] = true
			levels = append(levels, name)
		}
	}
	return strings.Join(levels, " ")
}

// exchangeForms extracts the inflected forms from an ECDICT exchange value of
// the form "p:plays/d:played/i:playing". Each value may contain several
// comma-separated forms; the prefix letter is irrelevant.
func exchangeForms(exchange string) []string {
	var forms []string
	for _, group := range strings.Split(exchange, "/") {
		_, value, ok := strings.Cut(group, ":")
		if !ok {
			continue
		}
		for _, form := range strings.Split(value, ",") {
			form = strings.ToLower(strings.TrimSpace(form))
			if form != "" {
				forms = append(forms, form)
			}
		}
	}
	return forms
}
