package annotate_test

import (
	"regexp"
	"strings"
	"testing"

	"openread/internal/annotate"
)

// dataS extracts the data-s attribute of the first span whose data-w equals
// word. It returns "" when no such span exists.
func dataS(out, word string) string {
	re := regexp.MustCompile(`<span data-w="` + regexp.QuoteMeta(word) + `" data-l="[^"]*" data-s="([0-9]+)">`)
	m := re.FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	return m[1]
}

func TestAnnotateWrapsWords(t *testing.T) {
	level := func(w string) string {
		if w == "truth" {
			return "gk"
		}
		return ""
	}
	out, err := annotate.Annotate("<p>It is a truth.</p>", level)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `<span data-w="truth" data-l="gk"`) {
		t.Fatalf("missing gk span: %s", out)
	}
	if !strings.Contains(out, `<span data-w="It" data-l=""`) {
		t.Fatalf("missing empty-level span: %s", out)
	}
	if strings.Contains(out, `<span data-w="."`) {
		t.Fatalf("punct should not be wrapped: %s", out)
	}
}

func TestAnnotateExactOutput(t *testing.T) {
	level := func(w string) string {
		if w == "truth" {
			return "gk"
		}
		return ""
	}
	out, err := annotate.Annotate("<p>It is a truth.</p>", level)
	if err != nil {
		t.Fatal(err)
	}
	want := `<p><span data-w="It" data-l="" data-s="0">It</span> ` +
		`<span data-w="is" data-l="" data-s="0">is</span> ` +
		`<span data-w="a" data-l="" data-s="0">a</span> ` +
		`<span data-w="truth" data-l="gk" data-s="0">truth</span>.</p>`
	if out != want {
		t.Fatalf("out = %q\nwant %q", out, want)
	}
}

func TestAnnotateSentenceSpansTextNodes(t *testing.T) {
	// "It is a truth." spans two text nodes; the sentence index must be
	// chapter-global, not reset per node.
	out, err := annotate.Annotate("<p>It is a <em>truth</em>. The sky is blue.</p>", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if got := dataS(out, "It"); got != "0" {
		t.Fatalf("It data-s = %q, want 0; out=%s", got, out)
	}
	if got := dataS(out, "truth"); got != "0" {
		t.Fatalf("truth data-s = %q, want 0; out=%s", got, out)
	}
	if got := dataS(out, "The"); got != "1" {
		t.Fatalf("The data-s = %q, want 1; out=%s", got, out)
	}
	if got := dataS(out, "blue"); got != "1" {
		t.Fatalf("blue data-s = %q, want 1; out=%s", got, out)
	}
	if !strings.Contains(out, `<em><span data-w="truth"`) {
		t.Fatalf("em structure not preserved around truth: %s", out)
	}
}

func TestAnnotateDecodesEntities(t *testing.T) {
	// &rsquo; decodes to a curly apostrophe, which is a word character and so
	// stays inside the token; the bare &amp; is punctuation and must be emitted
	// back as an entity, not wrapped and not double-escaped.
	out, err := annotate.Annotate("<p>It&rsquo;s &amp; so on.</p>", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `<span data-w="It’s" data-l="" data-s="0">It’s</span>`) {
		t.Fatalf("entity in word not decoded consistently: %s", out)
	}
	if !strings.Contains(out, ` &amp; `) {
		t.Fatalf("bare ampersand not preserved as entity: %s", out)
	}
	if strings.Contains(out, `data-w="&"`) {
		t.Fatalf("ampersand should not be wrapped: %s", out)
	}
}

func TestAnnotateEscapesAttributeApostrophe(t *testing.T) {
	// A straight apostrophe is a word character; data-w is HTML-escaped for
	// attribute content while the element text stays the raw surface form.
	out, err := annotate.Annotate("<p>don't stop.</p>", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	want := `<p><span data-w="don&#39;t" data-l="" data-s="0">don't</span> ` +
		`<span data-w="stop" data-l="" data-s="0">stop</span>.</p>`
	if out != want {
		t.Fatalf("out = %q\nwant %q", out, want)
	}
}

func TestAnnotateDoesNotWrapPunctuation(t *testing.T) {
	out, err := annotate.Annotate(`<p>"Well-known," (ok)!</p>`, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{`"`, `,`, `(`, `)`, `!`} {
		if strings.Contains(out, `<span data-w="`+p+`"`) {
			t.Fatalf("punctuation %q should not be wrapped: %s", p, out)
		}
	}
	// Internal hyphen is part of the word and must be kept.
	if !strings.Contains(out, `<span data-w="Well-known"`) {
		t.Fatalf("internal hyphen word lost: %s", out)
	}
}

func TestAnnotateSeparateBlocks(t *testing.T) {
	// Adjacent block text nodes must not merge into one word; the global pass
	// separates them so each stays its own token.
	out, err := annotate.Annotate("<p>Hello</p><p>World</p>", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `<span data-w="Hello"`) {
		t.Fatalf("Hello not wrapped: %s", out)
	}
	if !strings.Contains(out, `<span data-w="World"`) {
		t.Fatalf("World not wrapped: %s", out)
	}
	if strings.Contains(out, `data-w="HelloWorld"`) {
		t.Fatalf("block text nodes merged into one word: %s", out)
	}
}

func TestAnnotateDropsScriptAndStyle(t *testing.T) {
	out, err := annotate.Annotate(`<p>Hello <script>alert(1)</script> world <style>body{}</style>.</p>`, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"<script", "</script>", "<style", "alert"} {
		if strings.Contains(out, banned) {
			t.Fatalf("output must not contain %q: %s", banned, out)
		}
	}
	if !strings.Contains(out, `<span data-w="Hello"`) {
		t.Fatalf("Hello not wrapped: %s", out)
	}
	if !strings.Contains(out, `<span data-w="world"`) {
		t.Fatalf("world not wrapped: %s", out)
	}
}

func TestAnnotateDropsSelfClosingScript(t *testing.T) {
	out, err := annotate.Annotate("<p>Hello <script/>alert(1)</script> world.</p>", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"<script", "</script>"} {
		if strings.Contains(out, banned) {
			t.Fatalf("output must not contain %q: %s", banned, out)
		}
	}
	if !strings.Contains(out, `<span data-w="Hello"`) {
		t.Fatalf("Hello not wrapped: %s", out)
	}
	if !strings.Contains(out, `<span data-w="world"`) {
		t.Fatalf("world not wrapped: %s", out)
	}
	if !strings.Contains(out, `<span data-w="alert"`) {
		t.Fatalf("de-fanged script body should surface as prose: %s", out)
	}
}

func TestAnnotateStripsJSURIsWithEmbeddedTab(t *testing.T) {
	out, err := annotate.Annotate("<a href=\"java\tscript:alert(1)\">x</a>", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "javascript:") {
		t.Fatalf("embedded-tab javascript: URI must be stripped: %s", out)
	}
	if strings.Contains(out, "href=") {
		t.Fatalf("href attribute must be dropped: %s", out)
	}
	if !strings.Contains(out, `<span data-w="x"`) {
		t.Fatalf("x not wrapped: %s", out)
	}
}

func TestAnnotateStripsEventHandlers(t *testing.T) {
	out, err := annotate.Annotate(`<p onclick="alert(1)">Hi</p><img src="a.png" onerror="alert(1)"/>`, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "onclick") {
		t.Fatalf("onclick must be stripped: %s", out)
	}
	if strings.Contains(out, "onerror") {
		t.Fatalf("onerror must be stripped: %s", out)
	}
	if !strings.Contains(out, `src="a.png"`) {
		t.Fatalf("safe src attribute not preserved: %s", out)
	}
	if !strings.Contains(out, `<span data-w="Hi"`) {
		t.Fatalf("Hi not wrapped: %s", out)
	}
}

func TestAnnotateStripsJSURIs(t *testing.T) {
	out, err := annotate.Annotate(`<a href="javascript:alert(1)">x</a><img src="javascript:evil"/>`, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "javascript:") {
		t.Fatalf("javascript: URI must be stripped: %s", out)
	}
	if !strings.Contains(out, `<span data-w="x"`) {
		t.Fatalf("x not wrapped: %s", out)
	}
}

func TestAnnotatePreservesStructure(t *testing.T) {
	in := `<h1 class="x">Title <img src="a.png" alt="A &amp; B"/></h1><p>One <b>two</b> three.</p>`
	out, err := annotate.Annotate(in, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `<h1 class="x">`) {
		t.Fatalf("h1 attribute not preserved: %s", out)
	}
	if !strings.Contains(out, `<img src="a.png" alt="A &amp; B"/>`) {
		t.Fatalf("img tag/attribute entity not preserved: %s", out)
	}
	if !strings.Contains(out, `<b>`) || !strings.Contains(out, `</b>`) {
		t.Fatalf("b tag not preserved: %s", out)
	}
	if !strings.Contains(out, `<span data-w="Title"`) {
		t.Fatalf("heading text not wrapped: %s", out)
	}
}

func TestAnnotateDropsEmbeddingElements(t *testing.T) {
	out, err := annotate.Annotate(
		`<p>Before <iframe srcdoc="<script>alert(1)</script>"></iframe>`+
			` <object data="data:text/html,evil"></object>`+
			` <embed src="x"/></p><p>After.</p>`,
		func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"<iframe", "</iframe>", "<object", "</object>", "<embed", "</embed>", "srcdoc", "alert"} {
		if strings.Contains(out, banned) {
			t.Fatalf("output must not contain %q: %s", banned, out)
		}
	}
	if !strings.Contains(out, `<span data-w="Before"`) || !strings.Contains(out, `<span data-w="After"`) {
		t.Fatalf("surrounding prose must be wrapped: %s", out)
	}
}
