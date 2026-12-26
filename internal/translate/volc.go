// Package translate proxies 火山引擎 TextTranslate so the API keys stay
// server-side, caching each translation in the cache table keyed by
// sha256(sentence) so a repeated sentence never re-bills.
package translate

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ErrNotConfigured is returned when either Volc credential is empty.
var ErrNotConfigured = errors.New("api key not configured")

// Endpoint is the official TextTranslate API host
// (translate.volcengineapi.com, not the open.volcengineapi.com gateway).
// The HTTP layer leaves it at the production default; tests override it with
// an httptest.Server URL.
var Endpoint = "https://translate.volcengineapi.com"

// httpClient bounds upstream calls so a hung 火山 endpoint cannot stall the
// request indefinitely.
var httpClient = &http.Client{Timeout: 15 * time.Second}

// Volc V4 signing constants.
const (
	region  = "cn-north-1"
	service = "translate"
)

type volcRequest struct {
	SourceLanguage string   `json:"SourceLanguage"`
	TargetLanguage string   `json:"TargetLanguage"`
	TextList       []string `json:"TextList"`
}

type volcResponse struct {
	ResponseMetadata struct {
		Error *struct {
			Code string `json:"Code"`
		} `json:"Error"`
	} `json:"ResponseMetadata"`
	TranslationList []struct {
		Translation string `json:"Translation"`
	} `json:"TranslationList"`
}

// Translate returns the Chinese translation of sentence, consulting the cache
// before calling 火山引擎 TextTranslate. A blank sentence returns "" without
// any upstream call or cache write.
func Translate(ctx context.Context, db *sql.DB, accessKey, secretKey, sentence string) (string, error) {
	if accessKey == "" || secretKey == "" {
		return "", ErrNotConfigured
	}
	if blank(sentence) {
		return "", nil
	}

	cacheKey := sha256Hex(sentence)
	if cached, ok, err := cacheGet(db, "translate", cacheKey); err != nil {
		return "", err
	} else if ok {
		return cached, nil
	}

	result, err := callTextTranslate(ctx, accessKey, secretKey, sentence)
	if err != nil {
		return "", err
	}
	// Best-effort cache write: a transient DB failure must not discard a paid
	// translation (or invite a re-bill retry), so ignore the error.
	cachePut(db, "translate", cacheKey, result)
	return result, nil
}

func callTextTranslate(ctx context.Context, accessKey, secretKey, sentence string) (string, error) {
	body, err := json.Marshal(volcRequest{
		SourceLanguage: "en",
		TargetLanguage: "zh",
		TextList:       []string{sentence},
	})
	if err != nil {
		return "", fmt.Errorf("encode texttranslate request: %w", err)
	}

	query := url.Values{
		"Action":  {"TranslateText"},
		"Version": {"2020-06-01"},
	}.Encode()
	reqURL := strings.TrimRight(Endpoint, "/") + "/?" + query
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build texttranslate request: %w", err)
	}

	now := time.Now().UTC()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Date", now.Format("20060102T150405Z"))
	req.Header.Set("X-Content-Sha256", sha256HexBytes(body))
	req.Header.Set("Authorization", signV4(accessKey, secretKey, now, http.MethodPost, "/", query, body, req.URL.Host))

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("call texttranslate: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read texttranslate response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("texttranslate status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed volcResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("decode texttranslate response: %w", err)
	}
	if upstream := parsed.ResponseMetadata.Error; upstream != nil {
		return "", fmt.Errorf("texttranslate rejected request: %s", upstream.Code)
	}
	if len(parsed.TranslationList) == 0 {
		return "", errors.New("texttranslate returned no translations")
	}
	return parsed.TranslationList[0].Translation, nil
}

// signV4 computes a 火山引擎 V4 Authorization header following the official
// algorithm: a canonical request over method, path, query and a small set of
// headers, then a HMAC-SHA256 chain seeded by the secret key.
func signV4(accessKey, secretKey string, now time.Time, method, path, query string, body []byte, host string) string {
	date := now.Format("20060102")
	xDate := now.Format("20060102T150405Z")

	headers := map[string]string{
		"content-type":     "application/json",
		"host":             host,
		"x-content-sha256": sha256HexBytes(body),
		"x-date":           xDate,
	}

	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)

	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name)
		canonicalHeaders.WriteString(":")
		canonicalHeaders.WriteString(headers[name])
		canonicalHeaders.WriteString("\n")
	}
	signedHeaders := strings.Join(names, ";")

	canonicalRequest := strings.Join([]string{
		method, path, query, canonicalHeaders.String(), signedHeaders, sha256HexBytes(body),
	}, "\n")

	credentialScope := date + "/" + region + "/" + service + "/request"
	stringToSign := strings.Join([]string{
		"HMAC-SHA256",
		xDate,
		credentialScope,
		sha256HexBytes([]byte(canonicalRequest)),
	}, "\n")

	kDate := hmacSHA256([]byte(secretKey), []byte(date))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	kSigning := hmacSHA256(kService, []byte("request"))
	signature := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	return "HMAC-SHA256 Credential=" + accessKey + "/" + credentialScope +
		", SignedHeaders=" + signedHeaders +
		", Signature=" + signature
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func sha256Hex(s string) string {
	return sha256HexBytes([]byte(s))
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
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
