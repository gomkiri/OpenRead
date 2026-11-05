package annotate

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// abbreviations are whitespace-delimited units whose trailing period is part
// of the word rather than a sentence terminator. Entries are lowercase.
var abbreviations = map[string]bool{
	"mr":     true,
	"mrs":    true,
	"ms":     true,
	"dr":     true,
	"e.g":    true,
	"i.e":    true,
	"etc":    true,
	"st":     true,
	"jr":     true,
	"sr":     true,
	"prof":   true,
	"rev":    true,
	"gen":    true,
	"col":    true,
	"lt":     true,
	"capt":   true,
	"sgt":    true,
	"mt":     true,
	"fig":    true,
	"vol":    true,
	"messrs": true,
	"mmes":   true,
}

// Sentences splits text into sentences. A boundary is a '.', '?' or '!'
// followed by the end of the string, or by whitespace (optionally after a
// closing quote) and then a capital letter or an opening quote. Periods that
// belong to common abbreviations (Mr., Dr., e.g., i.e., …) do not split.
// Each returned sentence keeps its terminating punctuation and has no
// surrounding whitespace.
func Sentences(text string) []string {
	spans := sentenceSpans(text)
	sents := make([]string, len(spans))
	for i, sp := range spans {
		sents[i] = text[sp.start:sp.end]
	}
	return sents
}

// span is a half-open byte range [start, end) of a sentence.
type span struct {
	start, end int
}

// sentenceSpans computes the byte ranges of the sentences in text. The spans
// are contiguous over the non-whitespace text: every token of text falls in
// exactly one span.
func sentenceSpans(text string) []span {
	start := skipSpace(text, 0)
	var spans []span
	for i := start; i < len(text); i++ {
		c := text[i]
		if c != '.' && c != '?' && c != '!' {
			continue
		}
		if c == '.' && isAbbrevPeriod(text, i) {
			continue
		}
		j := skipClosingQuotes(text, i+1)
		if j >= len(text) {
			spans = append(spans, span{start, i + 1})
			start = j
			i = j - 1
			continue
		}
		k := skipSpace(text, j)
		if k == j {
			// No whitespace after the terminator: not a sentence boundary
			// (e.g. a decimal "3.14" or a period glued to the next word).
			continue
		}
		if k >= len(text) {
			spans = append(spans, span{start, i + 1})
			start = k
			i = k - 1
			continue
		}
		r, _ := utf8.DecodeRuneInString(text[k:])
		if unicode.IsUpper(r) || isOpeningQuote(r) {
			spans = append(spans, span{start, i + 1})
			start = k
			i = k - 1
		}
	}
	end := len(text)
	for end > start {
		r, s := utf8.DecodeLastRuneInString(text[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= s
	}
	if start < end {
		spans = append(spans, span{start, end})
	}
	return spans
}

// isAbbrevPeriod reports whether the period at i is part of a known
// abbreviation (Mr., e.g., …) and must therefore not end a sentence.
func isAbbrevPeriod(text string, i int) bool {
	start := i
	for start > 0 {
		r, s := utf8.DecodeLastRuneInString(text[:start])
		if !isAbbrevChar(r) {
			break
		}
		start -= s
	}
	return abbreviations[strings.ToLower(text[start:i])]
}

// isAbbrevChar reports whether r can be part of an abbreviation token:
// letters, digits, periods and apostrophes/hyphens. Quotes, parentheses and
// other punctuation delimit the token, so "Dr. and (Dr. are both recognized.
func isAbbrevChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) ||
		r == '.' || r == '\'' || r == '’' || r == '-'
}

// skipSpace advances i past leading Unicode whitespace.
func skipSpace(text string, i int) int {
	for i < len(text) {
		r, s := utf8.DecodeRuneInString(text[i:])
		if !unicode.IsSpace(r) {
			break
		}
		i += s
	}
	return i
}

// skipClosingQuotes advances i past closing quote characters that may follow
// a sentence terminator ("…", '…', …”).
func skipClosingQuotes(text string, i int) int {
	for i < len(text) {
		r, s := utf8.DecodeRuneInString(text[i:])
		if !isClosingQuote(r) {
			break
		}
		i += s
	}
	return i
}

func isClosingQuote(r rune) bool {
	return r == '"' || r == '\'' || r == '”' || r == '’'
}

func isOpeningQuote(r rune) bool {
	return r == '"' || r == '\'' || r == '“' || r == '‘'
}
