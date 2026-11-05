// Package annotate turns plain chapter text into word tokens and sentences.
// It is pure text processing: no database or I/O.
package annotate

import (
	"unicode"
	"unicode/utf8"
)

// Token is a single word-like unit in a text. Word is the surface form with
// leading/trailing punctuation stripped (internal apostrophes and hyphens are
// preserved). Start and End are byte offsets into the input string and
// delimit exactly the word characters, so text[Start:End] == Word.
type Token struct {
	Word  string
	Start int
	End   int
}

// Tokenize splits text into word tokens and returns, for each token, the
// index of the sentence it belongs to (as ordered by Sentences). Tokens are
// separated by whitespace and punctuation; leading/trailing punctuation on
// each token is stripped, while internal apostrophes and hyphens are kept.
func Tokenize(text string) ([]Token, []int) {
	spans := sentenceSpans(text)
	var (
		toks []Token
		sidx []int
		s    int
	)
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if !isWordChar(r) {
			i += size
			continue
		}
		start := i
		for i < len(text) {
			r2, s2 := utf8.DecodeRuneInString(text[i:])
			if !isWordChar(r2) {
				break
			}
			i += s2
		}
		word, ws, we := trimToken(text, start, i)
		if word == "" {
			continue
		}
		for s < len(spans)-1 && ws >= spans[s].end {
			s++
		}
		if s >= len(spans) {
			s = len(spans) - 1
		}
		toks = append(toks, Token{Word: word, Start: ws, End: we})
		sidx = append(sidx, s)
	}
	return toks, sidx
}

// isWordChar reports whether r may appear inside a token: letters, digits,
// apostrophes and hyphens. Separating punctuation (commas, periods, quotes,
// parentheses, …) and whitespace are not word characters.
func isWordChar(r rune) bool {
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	return r == '\'' || r == '’' || r == '-' || r == '‑'
}

// trimToken returns the raw token text[start:end] with leading and trailing
// punctuation removed, along with the adjusted byte offsets. The only
// punctuation reachable inside a raw token is apostrophes and hyphens, so
// stripping preserves internal apostrophes (don't) and hyphens (well-known).
func trimToken(text string, start, end int) (string, int, int) {
	ws := start
	for ws < end {
		r, s := utf8.DecodeRuneInString(text[ws:end])
		if !unicode.IsPunct(r) {
			break
		}
		ws += s
	}
	we := end
	for we > ws {
		r, s := utf8.DecodeLastRuneInString(text[ws:we])
		if !unicode.IsPunct(r) {
			break
		}
		we -= s
	}
	return text[ws:we], ws, we
}
