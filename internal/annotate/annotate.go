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
	start       int
	decoded     string
	startsBlock bool
}

// Annotate rewrites chapter HTML by wrapping every word token in a span that
// carries the word's surface form, its level and its chapter-global sentence
// index. Punctuation and whitespace are not wrapped. Script, style,
// iframe/object and embed elements (and their contents) are dropped entirely,
// and dangerous attributes — event handlers and javascript:/vbscript: URLs —
// are stripped; other structure is preserved while text-node content is
// rewritten.
//
// Inline text nodes can share a sentence. Block boundaries end the sentence
// even without punctuation, and data-s increases across the chapter.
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
	toks, sidx := tokenizeBlocks(concat, nodes)

	return rebuild(input, nodes, toks, sidx, level)
}

func tokenizeBlocks(text string, nodes []textNode) ([]Token, []int) {
	var tokens []Token
	var sentences []int
	start, sentence := 0, 0
	appendBlock := func(end int) {
		blockTokens, blockSentences := Tokenize(text[start:end])
		for i := range blockTokens {
			blockTokens[i].Start += start
			blockTokens[i].End += start
			sentences = append(sentences, sentence+blockSentences[i])
		}
		tokens = append(tokens, blockTokens...)
		if len(blockSentences) > 0 {
			sentence += blockSentences[len(blockSentences)-1] + 1
		}
		start = end
	}
	for _, node := range nodes {
		if node.startsBlock && node.start > start {
			appendBlock(node.start)
		}
	}
	appendBlock(len(text))
	return tokens, sentences
}

// collectTextNodes walks the HTML once and returns, in document order, every
// text node's decoded content together with its global byte offset. A single
// space is inserted between consecutive text nodes in the concatenation so
// that words at adjacent block boundaries do not merge; the separators exist
// only in the concatenation and never appear in the output. Content of
// <script>, <style>, <iframe> and <object> elements is excluded from
// tokenization.
func collectTextNodes(input string) ([]textNode, error) {
	z := xhtml.NewTokenizer(strings.NewReader(input))
	var nodes []textNode
	concatLen := 0
	skip := 0
	startsBlock := false
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			if z.Err() == io.EOF {
				return nodes, nil
			}
			return nil, z.Err()
		case xhtml.StartTagToken:
			name, _ := z.TagName()
			if isSkippedTag(name) {
				skip++
			} else if skip == 0 && isBlockTag(name) {
				startsBlock = true
			}
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			if isSkippedTag(name) && skip > 0 {
				skip--
			} else if skip == 0 && isBlockTag(name) {
				startsBlock = true
			}
		case xhtml.SelfClosingTagToken:
			if name, _ := z.TagName(); skip == 0 && isBlockTag(name) {
				startsBlock = true
			}
		case xhtml.TextToken:
			if skip == 0 {
				t := string(z.Text())
				nodes = append(nodes, textNode{start: concatLen, decoded: t, startsBlock: startsBlock})
				concatLen += len(t) + 1 // +1 for the inter-node separator
				startsBlock = false
			}
		}
	}
}

// Keep these boundaries aligned with the reader's sentence extraction.
func isBlockTag(name []byte) bool {
	switch string(name) {
	case "address", "article", "aside", "blockquote", "dd", "details", "div", "dl", "dt",
		"fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6",
		"header", "hgroup", "hr", "li", "main", "nav", "ol", "p", "pre", "section", "summary",
		"table", "td", "th", "tr", "ul":
		return true
	}
	return false
}

// rebuild walks the HTML a second time and re-emits the sanitized structure
// while rewriting text nodes with span-wrapped words. Script, style,
// iframe/object and embed elements and their contents are dropped entirely,
// and every re-emitted start or self-closing tag keeps only its safe
// attributes.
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
			name, _ := z.TagName()
			if isSkippedTag(name) {
				skip++
				continue
			}
			if isVoidDroppedTag(name) {
				continue
			}
			writeStartTag(&b, name, z, false)
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			if isSkippedTag(name) {
				if skip > 0 {
					skip--
				}
				continue
			}
			if isVoidDroppedTag(name) {
				continue
			}
			b.Write(z.Raw())
		case xhtml.TextToken:
			if skip == 0 {
				tokIdx = writeAnnotatedText(&b, nodes[nodeIdx], toks, sidx, level, tokIdx)
				nodeIdx++
			}
			// Skipped text (script/style/iframe/object content) is dropped.
		case xhtml.SelfClosingTagToken:
			name, _ := z.TagName()
			if isSkippedTag(name) || isVoidDroppedTag(name) {
				continue
			}
			writeStartTag(&b, name, z, true)
		default:
			// CommentToken, DoctypeToken.
			b.Write(z.Raw())
		}
	}
}

// safeAttr reports whether an attribute is safe to keep. Event handler
// attributes (names with a lower-cased "on" prefix) and URL attributes whose
// trimmed, lower-cased value starts with "javascript:" or "vbscript:" are
// dropped; everything else is safe.
func safeAttr(key, val []byte) bool {
	name := strings.ToLower(string(key))
	if strings.HasPrefix(name, "on") {
		return false
	}
	switch name {
	case "href", "src", "xlink:href", "formaction", "action", "poster", "srcdoc", "background":
		v := strings.ToLower(stripURLControl(strings.TrimSpace(string(val))))
		if strings.HasPrefix(v, "javascript:") || strings.HasPrefix(v, "vbscript:") {
			return false
		}
	}
	return true
}

// stripURLControl removes ASCII control characters (<= 0x1F — tab, LF, CR,
// FF, etc.), which browsers ignore when parsing a URL scheme, so a scheme
// check cannot be bypassed with embedded whitespace.
func stripURLControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r <= 0x1f {
			return -1
		}
		return r
	}, s)
}

// writeStartTag emits a start (selfClosing false) or self-closing
// (selfClosing true) tag, keeping only safe attributes with their values
// HTML-escaped for attribute content. name is the tag name already read from
// the tokenizer (TagName is one-shot and cannot be re-read).
func writeStartTag(b *strings.Builder, name []byte, z *xhtml.Tokenizer, selfClosing bool) {
	b.WriteByte('<')
	b.Write(name)
	for {
		key, val, more := z.TagAttr()
		if key == nil {
			// No (more) attributes: TagAttr returns nil, nil, false.
			break
		}
		if safeAttr(key, val) {
			b.WriteByte(' ')
			b.Write(key)
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(string(val)))
			b.WriteByte('"')
		}
		if !more {
			break
		}
	}
	if selfClosing {
		b.WriteString("/>")
	} else {
		b.WriteByte('>')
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

// isSkippedTag reports whether the element and its content must be dropped
// entirely. All are non-void (a matching end tag balances the skip counter):
// script/style are raw-text; iframe/object are embedding elements with no
// place in a book reader.
func isSkippedTag(name []byte) bool {
	switch string(name) {
	case "script", "style", "iframe", "object":
		return true
	}
	return false
}

// isVoidDroppedTag reports whether the element is void (no end tag) and must
// be dropped, which means it cannot participate in the skip counter.
func isVoidDroppedTag(name []byte) bool {
	return string(name) == "embed"
}
