package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openread/internal/books"
	"openread/internal/db"
	"openread/internal/httpapi"
)

type testSecrets struct{ raw string }

func (s *testSecrets) Load() (string, error) { return s.raw, nil }
func (s *testSecrets) Save(raw string) error { s.raw = raw; return nil }

func TestLocalImportPicturesAndResumeAfterMovingLibrary(t *testing.T) {
	const host = "127.0.0.1:49152"
	const token = "test-token"
	root := t.TempDir()
	bookDir := filepath.Join(root, "books")
	staging := filepath.Join(root, "staging")
	for _, dir := range []string{bookDir, staging} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(root, "openread.db")
	appDB, err := db.OpenLocal(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { appDB.Close() })
	dictionary := importedAppDB(t)
	secrets := &testSecrets{}
	handler := httpapi.NewLocal(appDB, dictionary, httpapi.LocalOptions{Host: host, Token: token, Books: bookDir, Staging: staging, Secrets: secrets})

	request := func(method, target, body, contentType, credential, origin string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+host+target, strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("X-OpenRead-Token", credential)
		req.Header.Set("Origin", origin)
		record := httptest.NewRecorder()
		handler.ServeHTTP(record, req)
		if record.Code != status {
			t.Fatalf("%s %s returned %d, expected %d: %s", method, target, record.Code, status, record.Body.String())
		}
		return record.Body.String()
	}

	request("GET", "/api/books", "", "", "", "", 401)
	request("POST", "/api/books/import", "", "", token, "http://127.0.0.1:49153", 403)
	request("GET", "/api/auth/me", "", "", token, "", 404)
	request("GET", "/api/books", "", "", token, "", 200)
	request("PUT", "/api/settings", `{"deepseek_api_key":"private-key"}`, "application/json", token, "http://"+host, 200)
	if got := request("GET", "/api/settings", "", "", token, "", 200); strings.Contains(got, "private-key") {
		t.Fatal("settings leak the secret")
	}

	input, err := os.ReadFile(buildOneChapterEPUB(t))
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "book.epub")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(input); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var imported struct{ ID int64 }
	if err := json.Unmarshal([]byte(request("POST", "/api/books/import", body.String(), writer.FormDataContentType(), token, "http://"+host, 200)), &imported); err != nil || imported.ID < 1 {
		t.Fatalf("import result: %#v (%v)", imported, err)
	}
	endpoint := fmt.Sprintf("/api/books/%d", imported.ID)
	chapter := request("GET", endpoint+"/chapters/0", "", "", token, "", 200)
	if !strings.Contains(chapter, "data-openread-image") || !strings.Contains(chapter, "gk") {
		t.Fatalf("missing local chapter image or annotation: %s", chapter)
	}
	request("GET", endpoint+"/chapters/0/image?src=../images/diagram%2520one.png", "", "", token, "", http.StatusOK)
	request("GET", "/api/lookup?word=truth", "", "", token, "", 200)
	request("PUT", endpoint+"/progress", `{"chapter_idx":0,"sentence_idx":2,"percent":40}`, "application/json", token, "http://"+host, 200)
	request("PUT", "/api/preferences", `{"theme":"dark"}`, "application/json", token, "http://"+host, 200)

	if err := appDB.Close(); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(root, "moved")
	if err := os.Rename(bookDir, moved); err != nil {
		t.Fatal(err)
	}
	appDB, err = db.OpenLocal(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "upload-interrupted.epub"), []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := books.RecoverLocal(appDB, moved, staging); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(staging); err != nil || len(entries) != 0 {
		t.Fatalf("staging was not cleaned: %v (%v)", entries, err)
	}
	handler = httpapi.NewLocal(appDB, dictionary, httpapi.LocalOptions{Host: host, Token: token, Books: moved, Staging: staging, Secrets: secrets})
	request("GET", endpoint+"/chapters/0/image?src=../images/diagram%2520one.png", "", "", token, "", 200)
	if got := request("GET", endpoint+"/progress", "", "", token, "", 200); !strings.Contains(got, `"sentence_idx":2`) {
		t.Fatalf("position did not persist: %s", got)
	}
	if got := request("GET", "/api/preferences", "", "", token, "", 200); !strings.Contains(got, `"theme":"dark"`) {
		t.Fatalf("preferences did not persist: %s", got)
	}
}
