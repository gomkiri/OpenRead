// Package annotate turns plain chapter text into word tokens and sentences.
// It is pure text processing: no database or I/O.
package annotate

import (
	"html"
	"io"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
)

// textNode is one text node of the input HTML, carrying the byte offset of its
// decoded text within the chapter-global concatenation used for tokenization.
type textNode struct {
	start   int
	decoded string
}

// Annotate rewrites chapter HTML by wrapping every word token in a span that
// carries the word's surface form, its level and its chapter-global sentence
// index. Punctuation and whitespace are not wrapped. Tags, attributes and
// overall structure are preserved byte-for-byte; only text-node content is
// rewritten.
//
// The token/sentence structure is computed with a single Tokenize pass over
// the concatenated decoded text of all text nodes in document order, so the
// data-s sentence index is globally monotonic across the whole chapter even
// when a sentence spans several text nodes.
func Annotate(input string, level func(word string) string) (string, error) {
	if level == nil {
		level = func(string) string { return "" }
	}

	nodes, err := collectTextNodes(input)
	if err != nil {
		return "", err
	}

	parts := make([]string, len(nodes))
	for i, n := range nodes {
		parts[i] = n.decoded
	}
	concat := strings.Join(parts, " ")
	toks, sidx := Tokenize(concat)

	return rebuild(input, nodes, toks, sidx, level)
}

// collectTextNodes walks the HTML once and returns, in document order, every
// text node's decoded content together with its global byte offset. A single
// space is inserted between consecutive text nodes in the concatenation so
// that words at adjacent block boundaries do not merge; the separators exist
// only in the concatenation and never appear in the output. Content of
// <script> and <style> elements is excluded from tokenization.
func collectTextNodes(input string) ([]textNode, error) {
	z := xhtml.NewTokenizer(strings.NewReader(input))
	var nodes []textNode
	concatLen := 0
	skip := 0
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			if z.Err() == io.EOF {
				return nodes, nil
			}
			return nil, z.Err()
		case xhtml.StartTagToken:
			if name, _ := z.TagName(); isSkippedTag(name) {
				skip++
			}
		case xhtml.EndTagToken:
			if name, _ := z.TagName(); isSkippedTag(name) && skip > 0 {
				skip--
			}
		case xhtml.TextToken:
			if skip == 0 {
				t := string(z.Text())
				nodes = append(nodes, textNode{start: concatLen, decoded: t})
				concatLen += len(t) + 1 // +1 for the inter-node separator
			}
		}
	}
}

// rebuild walks the HTML a second time and emits every non-text token
// byte-for-byte while rewriting text nodes with span-wrapped words.
func rebuild(input string, nodes []textNode, toks []Token, sidx []int, level func(word string) string) (string, error) {
	z := xhtml.NewTokenizer(strings.NewReader(input))
	var b strings.Builder
	nodeIdx := 0
	tokIdx := 0
	skip := 0
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			if z.Err() == io.EOF {
				return b.String(), nil
			}
			return "", z.Err()
		case xhtml.StartTagToken:
			if name, _ := z.TagName(); isSkippedTag(name) {
				skip++
			}
			b.Write(z.Raw())
		case xhtml.EndTagToken:
			if name, _ := z.TagName(); isSkippedTag(name) && skip > 0 {
				skip--
			}
			b.Write(z.Raw())
		case xhtml.TextToken:
			if skip == 0 {
				tokIdx = writeAnnotatedText(&b, nodes[nodeIdx], toks, sidx, level, tokIdx)
				nodeIdx++
			} else {
				b.Write(z.Raw())
			}
		default:
			// SelfClosingTagToken, CommentToken, DoctypeToken.
			b.Write(z.Raw())
		}
	}
}

// writeAnnotatedText rewrites one text node: the words of the global token
// stream that fall inside the node become spans, everything else is emitted
// escaped so entities round-trip. It returns the advanced token index.
func writeAnnotatedText(b *strings.Builder, node textNode, toks []Token, sidx []int, level func(word string) string, tokIdx int) int {
	text := node.decoded
	nodeEnd := node.start + len(text)
	pos := 0
	for tokIdx < len(toks) && toks[tokIdx].Start < nodeEnd {
		tk := toks[tokIdx]
		if tk.End > nodeEnd || tk.Start < node.start {
			// A token straddling a node boundary cannot be represented as a
			// single span; skip it rather than corrupting the structure.
			tokIdx++
			continue
		}
		ls, le := tk.Start-node.start, tk.End-node.start
		b.WriteString(html.EscapeString(text[pos:ls]))
		writeSpan(b, tk.Word, level(tk.Word), sidx[tokIdx])
		pos = le
		tokIdx++
	}
	b.WriteString(html.EscapeString(text[pos:]))
	return tokIdx
}

// writeSpan emits one word span. data-w carries the surface form escaped for
// attribute content; the element text is the raw word (word characters never
// need escaping in text content).
func writeSpan(b *strings.Builder, word, lvl string, s int) {
	b.WriteString(`<span data-w="`)
	b.WriteString(html.EscapeString(word))
	b.WriteString(`" data-l="`)
	b.WriteString(html.EscapeString(lvl))
	b.WriteString(`" data-s="`)
	b.WriteString(strconv.Itoa(s))
	b.WriteString(`">`)
	b.WriteString(word)
	b.WriteString(`</span>`)
}

// isSkippedTag reports whether the tag's content is raw/RCDATA that must not
// be tokenized as prose.
func isSkippedTag(name []byte) bool {
	switch string(name) {
	case "script", "style":
		return true
	}
	return false
}
