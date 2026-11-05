package annotate_test

import (
	"strings"
	"testing"

	"openread/internal/annotate"
)

func TestTokenizeAndSentences(t *testing.T) {
	text := "It is a truth, universally acknowledged. However little known!"
	toks, sidx := annotate.Tokenize(text)
	if len(toks) == 0 {
		t.Fatal("no tokens")
	}
	if toks[3].Word != "truth" {
		t.Fatalf("punct not stripped: %q", toks[3].Word)
	}
	sents := annotate.Sentences(text)
	if len(sents) != 2 {
		t.Fatalf("sentences: %d", len(sents))
	}
	// 第一个 token 属句 0，最后一个属句 1
	if sidx[0] != 0 || sidx[len(sidx)-1] != 1 {
		t.Fatalf("sentence mapping wrong: %v", sidx)
	}
}

func TestTokenByteOffsets(t *testing.T) {
	text := "It is a truth,"
	toks, _ := annotate.Tokenize(text)
	if len(toks) != 4 {
		t.Fatalf("tokens = %+v", toks)
	}
	want := annotate.Token{Word: "truth", Start: 8, End: 13}
	if toks[3] != want {
		t.Fatalf("token = %+v, want %+v", toks[3], want)
	}
	// Start/End must delimit exactly the word characters, not the comma.
	if text[toks[3].Start:toks[3].End] != "truth" {
		t.Fatalf("slice = %q", text[toks[3].Start:toks[3].End])
	}
}

func TestTokenizePreservesInternalPunctuation(t *testing.T) {
	text := "don't well-known Mary's"
	toks, _ := annotate.Tokenize(text)
	got := words(toks)
	want := []string{"don't", "well-known", "Mary's"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("words = %v, want %v", got, want)
	}
}

func TestTokenizeStripsEdgePunctuation(t *testing.T) {
	text := `"Hello," ('tis) -- (well-known)`
	toks, _ := annotate.Tokenize(text)
	got := words(toks)
	want := []string{"Hello", "tis", "well-known"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("words = %v, want %v", got, want)
	}
}

func TestTokenizeUnicodeApostrophe(t *testing.T) {
	text := "don’t" // don’t (curly apostrophe)
	toks, _ := annotate.Tokenize(text)
	if len(toks) != 1 || toks[0].Word != "don’t" {
		t.Fatalf("tokens = %+v", toks)
	}
}

func TestSentencesAbbreviations(t *testing.T) {
	text := "Mr. Smith and Dr. Jones, e.g. the committee, i.e. the board, met at noon. Then they left."
	sents := annotate.Sentences(text)
	if len(sents) != 2 {
		t.Fatalf("sentences = %q, want 2", sents)
	}
}

func TestSentencesAbbreviationAfterQuote(t *testing.T) {
	text := `He said "Dr. Smith left." Then he went.`
	sents := annotate.Sentences(text)
	if len(sents) != 2 {
		t.Fatalf("sentences = %q, want 2", sents)
	}
}

func TestSentencesQuestionExclamationQuote(t *testing.T) {
	text := `She said "Hello." "How are you?" He left!`
	sents := annotate.Sentences(text)
	if len(sents) != 3 {
		t.Fatalf("sentences = %q, want 3", sents)
	}
}

func TestSentenceMappingAgrees(t *testing.T) {
	text := "First sentence here. Second one here! Third here?"
	toks, sidx := annotate.Tokenize(text)
	sents := annotate.Sentences(text)
	if len(sents) != 3 {
		t.Fatalf("sentences = %d", len(sents))
	}
	if len(sidx) != len(toks) {
		t.Fatalf("sidx len %d != toks len %d", len(sidx), len(toks))
	}
	prev := 0
	for i, tk := range toks {
		if sidx[i] < 0 || sidx[i] >= len(sents) {
			t.Fatalf("token %d sidx %d out of range", i, sidx[i])
		}
		if !strings.Contains(sents[sidx[i]], tk.Word) {
			t.Fatalf("token %q not in sentence %d %q", tk.Word, sidx[i], sents[sidx[i]])
		}
		if sidx[i] < prev {
			t.Fatalf("sidx not monotonic: %v", sidx)
		}
		prev = sidx[i]
	}
	if sidx[len(sidx)-1] != len(sents)-1 {
		t.Fatalf("last token sentence %d, want %d", sidx[len(sidx)-1], len(sents)-1)
	}
}

func TestSentencesIncludeClosingQuote(t *testing.T) {
	text := `He said "Hello." Then he left.`
	sents := annotate.Sentences(text)
	want := []string{`He said "Hello."`, `Then he left.`}
	if len(sents) != 2 || sents[0] != want[0] || sents[1] != want[1] {
		t.Fatalf("sentences = %q, want %q", sents, want)
	}
}

func TestSentencesNoSplitWithoutSpace(t *testing.T) {
	// A period glued to the next word (no whitespace) is not a boundary,
	// e.g. "3.14" or "U.S. Army" abbreviations.
	text := "It was 3.14 meters. He left."
	sents := annotate.Sentences(text)
	if len(sents) != 2 {
		t.Fatalf("sentences = %q, want 2", sents)
	}
}

func TestTokenizeEmpty(t *testing.T) {
	toks, sidx := annotate.Tokenize("")
	if len(toks) != 0 || len(sidx) != 0 {
		t.Fatalf("toks=%v sidx=%v", toks, sidx)
	}
	if sents := annotate.Sentences(""); len(sents) != 0 {
		t.Fatalf("sents=%v", sents)
	}
}

func words(toks []annotate.Token) []string {
	out := make([]string, len(toks))
	for i, tk := range toks {
		out[i] = tk.Word
	}
	return out
}
