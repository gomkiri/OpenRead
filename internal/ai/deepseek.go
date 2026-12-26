// Package ai proxies DeepSeek grammar explanations so the API key stays
// server-side, caching each explanation in the cache table keyed by
// sha256(sentence) so a repeated sentence never re-bills.
package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// ErrNotConfigured is returned when the DeepSeek API key is empty.
var ErrNotConfigured = errors.New("api key not configured")

// BaseURL is the DeepSeek API host. The HTTP layer sets it from config at
// startup; tests override it with an httptest.Server URL.
var BaseURL = "https://api.deepseek.com"

// Model is the DeepSeek model used for grammar explanations.
var Model = "deepseek-flash"

// httpClient bounds upstream calls so a hung DeepSeek endpoint cannot stall
// the request indefinitely.
var httpClient = &http.Client{Timeout: 60 * time.Second}

// systemPrompt instructs the model to explain the sentence's structure and
// fixed collocations, in Chinese, using the section markers splitExplanation
// parses.
const systemPrompt = "你是一名英语语法老师。请用中文解释下面英文句子的句子结构和固定搭配。\n" +
	"严格按以下格式输出，不要有多余内容：\n" +
	"【结构】<句子结构讲解>\n" +
	"【搭配】<固定搭配讲解>\n" +
	"不要翻译整句，保持简洁。"

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Explanation is a grammar explanation split into its two parts. When the
// model does not use the section markers, everything lands in Structure and
// Collocations is empty.
type Explanation struct {
	Structure    string `json:"structure"`
	Collocations string `json:"collocations"`
}

// Explain returns the Chinese grammar explanation of sentence, consulting
// the cache before calling DeepSeek. A blank sentence returns an empty
// Explanation without any upstream call or cache write. The cache stores the
// model's raw response (with section markers); splitting happens on every
// read so changing the split rules does not invalidate existing entries.
func Explain(ctx context.Context, db *sql.DB, key, sentence string) (Explanation, error) {
	if key == "" {
		return Explanation{}, ErrNotConfigured
	}
	if blank(sentence) {
		return Explanation{}, nil
	}

	cacheKey := sha256Hex(sentence)
	if cached, ok, err := cacheGet(db, "ai", cacheKey); err != nil {
		return Explanation{}, err
	} else if ok {
		return splitExplanation(cached), nil
	}

	raw, err := callDeepSeek(ctx, key, sentence)
	if err != nil {
		return Explanation{}, err
	}
	// Best-effort cache write: a transient DB failure must not discard a paid
	// explanation (or invite a re-bill retry), so ignore the error.
	cachePut(db, "ai", cacheKey, raw)
	return splitExplanation(raw), nil
}

// Section markers the model is asked to emit.
const (
	structureMarker    = "【结构】"
	collocationsMarker = "【搭配】"
)

// splitExplanation splits a raw model response into its two sections. A
// response without markers is returned entirely as Structure; a response with
// only one marker leaves the other section empty. If the markers appear in
// reverse order, the text between them is the collocations section and the
// text after the structure marker is the structure section.
func splitExplanation(raw string) Explanation {
	sIdx := strings.Index(raw, structureMarker)
	cIdx := strings.Index(raw, collocationsMarker)
	if sIdx < 0 && cIdx < 0 {
		return Explanation{Structure: strings.TrimSpace(raw)}
	}
	if sIdx < 0 {
		return Explanation{Collocations: strings.TrimSpace(raw[cIdx+len(collocationsMarker):])}
	}
	if cIdx < 0 {
		return Explanation{Structure: strings.TrimSpace(raw[sIdx+len(structureMarker):])}
	}
	if cIdx < sIdx {
		return Explanation{
			Structure:    strings.TrimSpace(raw[sIdx+len(structureMarker):]),
			Collocations: strings.TrimSpace(raw[cIdx+len(collocationsMarker) : sIdx]),
		}
	}
	return Explanation{
		Structure:    strings.TrimSpace(raw[sIdx+len(structureMarker) : cIdx]),
		Collocations: strings.TrimSpace(raw[cIdx+len(collocationsMarker):]),
	}
}

func callDeepSeek(ctx context.Context, key, sentence string) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model: Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: sentence},
		},
	})
	if err != nil {
		return "", fmt.Errorf("encode chat request: %w", err)
	}

	reqURL := strings.TrimRight(BaseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("call deepseek: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read deepseek response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("deepseek status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed chatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("decode deepseek response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("deepseek returned no choices")
	}
	return parsed.Choices[0].Message.Content, nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// blank reports whether s contains no unicode letter or digit after trimming
// surrounding whitespace.
func blank(s string) bool {
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func cacheGet(db *sql.DB, kind, key string) (string, bool, error) {
	var value string
	err := db.QueryRow(
		`SELECT value FROM cache WHERE kind = ? AND key = ?`, kind, key,
	).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("query cache: %w", err)
	}
	return value, true, nil
}

func cachePut(db *sql.DB, kind, key, value string) error {
	if _, err := db.Exec(
		`INSERT OR IGNORE INTO cache (kind, key, value) VALUES (?, ?, ?)`,
		kind, key, value,
	); err != nil {
		return fmt.Errorf("write cache: %w", err)
	}
	return nil
}
