package translate_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	_ "modernc.org/sqlite"

	"openread/internal/db"
	"openread/internal/translate"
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

type volcRequestBody struct {
	SourceLanguage string   `json:"SourceLanguage"`
	TargetLanguage string   `json:"TargetLanguage"`
	TextList       []string `json:"TextList"`
}

func TestTranslateHitsVolcAndCaches(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)

		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "HMAC-SHA256 Credential=ak/") ||
			!strings.Contains(auth, "SignedHeaders=") ||
			!strings.Contains(auth, "Signature=") {
			t.Errorf("Authorization = %q, want HMAC-SHA256 Credential=... SignedHeaders=... Signature=...", auth)
		}
		if r.Header.Get("X-Date") == "" {
			t.Error("missing X-Date header")
		}
		if r.Header.Get("X-Content-Sha256") == "" {
			t.Error("missing X-Content-Sha256 header")
		}

		var body volcRequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.SourceLanguage != "en" || body.TargetLanguage != "zh" {
			t.Errorf("languages = %q/%q, want en/zh", body.SourceLanguage, body.TargetLanguage)
		}
		if len(body.TextList) != 1 || body.TextList[0] != "Hello world." {
			t.Errorf("TextList = %v, want [Hello world.]", body.TextList)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"TranslationList": []map[string]any{{"Translation": "你好，世界。"}},
		})
	}))
	defer srv.Close()

	oldEndpoint := translate.Endpoint
	translate.Endpoint = srv.URL
	t.Cleanup(func() { translate.Endpoint = oldEndpoint })

	appDB := newAppDB(t)

	got, err := translate.Translate(context.Background(), appDB, "ak", "sk", "Hello world.")
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	if got != "你好，世界。" {
		t.Errorf("Translate = %q, want %q", got, "你好，世界。")
	}
	if atomic.LoadInt64(&calls) != 1 {
		t.Errorf("upstream calls after first Translate = %d, want 1", atomic.LoadInt64(&calls))
	}

	got, err = translate.Translate(context.Background(), appDB, "ak", "sk", "Hello world.")
	if err != nil {
		t.Fatalf("Translate (cached): %v", err)
	}
	if got != "你好，世界。" {
		t.Errorf("cached Translate = %q, want %q", got, "你好，世界。")
	}
	if atomic.LoadInt64(&calls) != 1 {
		t.Errorf("upstream calls after cached Translate = %d, want 1", atomic.LoadInt64(&calls))
	}
}

func TestTranslateNotConfigured(t *testing.T) {
	appDB := newAppDB(t)

	cases := []struct{ access, secret string }{
		{"", "sk"},
		{"ak", ""},
		{"", ""},
	}
	for _, c := range cases {
		_, err := translate.Translate(context.Background(), appDB, c.access, c.secret, "Hello.")
		if !errors.Is(err, translate.ErrNotConfigured) {
			t.Errorf("Translate(access=%q, secret=%q) err = %v, want ErrNotConfigured", c.access, c.secret, err)
		}
	}
}

func TestTranslateBlankSentence(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
	}))
	defer srv.Close()

	oldEndpoint := translate.Endpoint
	translate.Endpoint = srv.URL
	t.Cleanup(func() { translate.Endpoint = oldEndpoint })

	appDB := newAppDB(t)

	for _, s := range []string{"", "   ", "!!!", "...", "，。！？"} {
		got, err := translate.Translate(context.Background(), appDB, "ak", "sk", s)
		if err != nil {
			t.Errorf("Translate(%q): %v", s, err)
		}
		if got != "" {
			t.Errorf("Translate(%q) = %q, want empty", s, got)
		}
	}
	if atomic.LoadInt64(&calls) != 0 {
		t.Errorf("upstream calls for blank sentences = %d, want 0", atomic.LoadInt64(&calls))
	}
}
