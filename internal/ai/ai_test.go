package ai_test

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

	"openread/internal/ai"
	"openread/internal/db"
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

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequestBody struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

func TestExplainHitsDeepSeekAndCaches(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)

		if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
			t.Errorf("Authorization = %q, want Bearer sk-test", got)
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %q, want /v1/chat/completions", r.URL.Path)
		}

		var body chatRequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.Model != "deepseek-flash" {
			t.Errorf("model = %q, want deepseek-flash", body.Model)
		}
		var foundUser bool
		for _, m := range body.Messages {
			if m.Role == "user" && strings.Contains(m.Content, "The quick brown fox.") {
				foundUser = true
			}
		}
		if !foundUser {
			t.Errorf("messages = %+v, want a user message containing the sentence", body.Messages)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": "这是一个主谓宾结构。"}},
			},
		})
	}))
	defer srv.Close()

	oldBaseURL := ai.BaseURL
	ai.BaseURL = srv.URL
	t.Cleanup(func() { ai.BaseURL = oldBaseURL })

	appDB := newAppDB(t)

	got, err := ai.Explain(context.Background(), appDB, "sk-test", "The quick brown fox.")
	if err != nil {
		t.Fatalf("Explain: %v", err)
	}
	if got != "这是一个主谓宾结构。" {
		t.Errorf("Explain = %q, want %q", got, "这是一个主谓宾结构。")
	}
	if atomic.LoadInt64(&calls) != 1 {
		t.Errorf("upstream calls after first Explain = %d, want 1", atomic.LoadInt64(&calls))
	}

	got, err = ai.Explain(context.Background(), appDB, "sk-test", "The quick brown fox.")
	if err != nil {
		t.Fatalf("Explain (cached): %v", err)
	}
	if got != "这是一个主谓宾结构。" {
		t.Errorf("cached Explain = %q, want %q", got, "这是一个主谓宾结构。")
	}
	if atomic.LoadInt64(&calls) != 1 {
		t.Errorf("upstream calls after cached Explain = %d, want 1", atomic.LoadInt64(&calls))
	}
}

func TestExplainNotConfigured(t *testing.T) {
	appDB := newAppDB(t)

	_, err := ai.Explain(context.Background(), appDB, "", "Hello.")
	if !errors.Is(err, ai.ErrNotConfigured) {
		t.Errorf("Explain err = %v, want ErrNotConfigured", err)
	}
}

func TestExplainBlankSentence(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
	}))
	defer srv.Close()

	oldBaseURL := ai.BaseURL
	ai.BaseURL = srv.URL
	t.Cleanup(func() { ai.BaseURL = oldBaseURL })

	appDB := newAppDB(t)

	for _, s := range []string{"", "   ", "!!!", "...", "，。！？"} {
		got, err := ai.Explain(context.Background(), appDB, "sk", s)
		if err != nil {
			t.Errorf("Explain(%q): %v", s, err)
		}
		if got != "" {
			t.Errorf("Explain(%q) = %q, want empty", s, got)
		}
	}
	if atomic.LoadInt64(&calls) != 0 {
		t.Errorf("upstream calls for blank sentences = %d, want 0", atomic.LoadInt64(&calls))
	}
}
