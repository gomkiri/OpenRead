package httpapi_test

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"openread/internal/ai"
	"openread/internal/config"
	"openread/internal/db"
	"openread/internal/ecdict"
	"openread/internal/httpapi"
	"openread/internal/progress"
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

// newECDict builds a temporary ECDICT-style SQLite database whose only word
// is "truth" -> tag "gk".
func newECDict(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ecdict.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open ecdict db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	if _, err := conn.Exec(`CREATE TABLE stardict (
		id INTEGER PRIMARY KEY,
		word TEXT,
		phonetic TEXT,
		translation TEXT,
		tag TEXT,
		exchange TEXT
	)`); err != nil {
		t.Fatalf("create stardict: %v", err)
	}
	if _, err := conn.Exec(
		`INSERT INTO stardict(word, phonetic, translation, tag, exchange)
		 VALUES(?, ?, ?, ?, ?)`,
		"truth", "truːθ", "n. 真相", "gk", "",
	); err != nil {
		t.Fatalf("insert stardict: %v", err)
	}
	return path
}

// importedAppDB returns an app DB whose ECDICT data resolves "truth" -> "gk".
func importedAppDB(t *testing.T) *sql.DB {
	t.Helper()
	appDB := newAppDB(t)
	if err := ecdict.Import(appDB, newECDict(t)); err != nil {
		t.Fatalf("ecdict.Import: %v", err)
	}
	return appDB
}

// buildOneChapterEPUB writes a minimal single-chapter EPUB whose body contains
// the word "truth" so annotation wraps it in a data-l="gk" span.
func buildOneChapterEPUB(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "book.epub")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create epub file: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	addText := func(name, content string) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}

	addText("mimetype", "application/epub+zip")
	addText("META-INF/container.xml", `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)
	addText("OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="bookid" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:title>Test Book</dc:title>
    <dc:creator>Jane Author</dc:creator>
    <dc:identifier id="bookid">urn:uuid:test</dc:identifier>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="chapter1" href="text/chapter1.xhtml" media-type="application/xhtml+xml"/>
    <item id="diagram" href="images/diagram%20one.png" media-type="image/png"/>
  </manifest>
  <spine><itemref idref="chapter1"/></spine>
</package>`)
	addText("OEBPS/text/chapter1.xhtml", `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Chapter One</title></head>
<body><h1>Chapter 1</h1><p>The truth is out there.</p>
<img src="../images/diagram%20one.png" alt="Diagram" />
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">
  <image xlink:href="../images/diagram%20one.png" />
</svg></body>
</html>`)
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jX8sAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	addText("OEBPS/images/diagram one.png", string(png))

	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return path
}

// newClient returns an http.Client that stores and replays cookies.
func newClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &http.Client{Jar: jar}
}

func do(t *testing.T, client *http.Client, method, url string, body io.Reader, contentType string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(b)
}

func postJSON(t *testing.T, client *http.Client, url string, v any) (*http.Response, string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return do(t, client, "POST", url, bytes.NewReader(b), "application/json")
}

func putJSON(t *testing.T, client *http.Client, url string, v any) (*http.Response, string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return do(t, client, "PUT", url, bytes.NewReader(b), "application/json")
}

func get(t *testing.T, client *http.Client, url string) (*http.Response, string) {
	t.Helper()
	return do(t, client, "GET", url, nil, "")
}

// postEpub uploads the EPUB at epubPath as the multipart "file" field.
func postEpub(t *testing.T, client *http.Client, url, epubPath string) (*http.Response, string) {
	t.Helper()
	data, err := os.ReadFile(epubPath)
	if err != nil {
		t.Fatalf("read epub: %v", err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "book.epub")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return do(t, client, "POST", url, &buf, mw.FormDataContentType())
}

func setupAdmin(t *testing.T, client *http.Client, base string) {
	t.Helper()
	resp, body := postJSON(t, client, base+"/api/auth/setup", map[string]string{"username": "admin", "password": "adminpw"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup status %d: %s", resp.StatusCode, body)
	}
}

func login(t *testing.T, client *http.Client, base, username, password string) {
	t.Helper()
	resp, body := postJSON(t, client, base+"/api/auth/login", map[string]string{"username": username, "password": password})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status %d: %s", resp.StatusCode, body)
	}
}

// prefsDTO mirrors the preferences JSON shape returned by the API.
type prefsDTO struct {
	FontSize   int     `json:"font_size"`
	LineHeight float64 `json:"line_height"`
	ParaGap    float64 `json:"para_gap"`
	PageWidth  float64 `json:"page_width"`
	Theme      string  `json:"theme"`
	Level      string  `json:"level"`
}

// testServer starts a test server with a fresh application database and
// returns its base URL together with the database handle.
func testServer(t *testing.T) (string, *sql.DB) {
	t.Helper()
	appDB := newAppDB(t)
	cfg := config.Config{DataDir: t.TempDir()}
	srv := httptest.NewServer(httpapi.New(cfg, appDB))
	t.Cleanup(srv.Close)
	return srv.URL, appDB
}

// prefsServer starts a test server with a fresh application database and
// returns its base URL.
func prefsServer(t *testing.T) string {
	t.Helper()
	base, _ := testServer(t)
	return base
}

// adminClient returns a client logged in as the administrator. The setup is
// attempted only once per server: if an admin already exists the client logs
// in as it instead.
func adminClient(t *testing.T, base string) *http.Client {
	t.Helper()
	admin := newClient(t)
	resp, body := postJSON(t, admin, base+"/api/auth/setup", map[string]string{"username": "admin", "password": "adminpw"})
	switch resp.StatusCode {
	case http.StatusOK:
		// The setup response logged the admin client in.
	case http.StatusConflict:
		// An admin already exists; log in as it instead.
		login(t, admin, base, "admin", "adminpw")
	default:
		t.Fatalf("setup status %d: %s", resp.StatusCode, body)
	}
	return admin
}

// createUser creates a user with the given role through the admin API.
func createUser(t *testing.T, admin *http.Client, base, username, password, role string) {
	t.Helper()
	resp, body := postJSON(t, admin, base+"/api/admin/users", map[string]string{
		"username": username,
		"password": password,
		"role":     role,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create %s %q status %d: %s", role, username, resp.StatusCode, body)
	}
}

// readerClient creates a reader account through the admin API and returns a
// client whose cookie jar carries that reader's session. The admin setup is
// attempted only once per server, so calling this twice with different
// usernames yields two independent users.
func readerClient(t *testing.T, base, username string) *http.Client {
	t.Helper()
	admin := adminClient(t, base)
	createUser(t, admin, base, username, "readerpw", "reader")
	client := newClient(t)
	login(t, client, base, username, "readerpw")
	return client
}

// currentUserID returns the id of the user the client is logged in as.
func currentUserID(t *testing.T, client *http.Client, base string) int64 {
	t.Helper()
	resp, body := get(t, client, base+"/api/auth/me")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me status %d: %s", resp.StatusCode, body)
	}
	var u struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &u); err != nil {
		t.Fatalf("decode me body %q: %v", body, err)
	}
	return u.ID
}

// listedUser is one entry of the admin users list.
type listedUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// listUsers returns the users the admin API lists.
func listUsers(t *testing.T, admin *http.Client, base string) []listedUser {
	t.Helper()
	resp, body := get(t, admin, base+"/api/admin/users")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list users status %d: %s", resp.StatusCode, body)
	}
	var users []listedUser
	if err := json.Unmarshal([]byte(body), &users); err != nil {
		t.Fatalf("decode users body %q: %v", body, err)
	}
	return users
}

// userExists reports whether the admin users list still contains username.
func userExists(t *testing.T, admin *http.Client, base, username string) bool {
	t.Helper()
	for _, u := range listUsers(t, admin, base) {
		if u.Username == username {
			return true
		}
	}
	return false
}

// adminCount counts the administrators the admin API lists.
func adminCount(t *testing.T, admin *http.Client, base string) int {
	t.Helper()
	n := 0
	for _, u := range listUsers(t, admin, base) {
		if u.Role == "admin" {
			n++
		}
	}
	return n
}

// decodeSettings decodes an admin settings response body.
func decodeSettings(t *testing.T, body string) map[string]string {
	t.Helper()
	var s map[string]string
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("decode settings body %q: %v", body, err)
	}
	return s
}

// decodePrefs decodes a preferences response body.
func decodePrefs(t *testing.T, body string) prefsDTO {
	t.Helper()
	var p prefsDTO
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatalf("decode preferences body %q: %v", body, err)
	}
	return p
}

func TestPreferencesGetReturnsDefaultsForNewUser(t *testing.T) {
	base := prefsServer(t)
	client := readerClient(t, base, "reader")

	resp, body := get(t, client, base+"/api/preferences")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get preferences status %d: %s", resp.StatusCode, body)
	}
	if strings.Contains(body, "updated_at") {
		t.Errorf("preferences response must not expose updated_at: %s", body)
	}
	// The response shape is fixed: exactly these six fields, no more.
	var fields map[string]any
	if err := json.Unmarshal([]byte(body), &fields); err != nil {
		t.Fatalf("decode preferences body %q: %v", body, err)
	}
	want := map[string]bool{
		"font_size": true, "line_height": true, "para_gap": true,
		"page_width": true, "theme": true, "level": true,
	}
	for k := range fields {
		if !want[k] {
			t.Errorf("unexpected field %q in preferences response: %s", k, body)
		}
		delete(want, k)
	}
	for k := range want {
		t.Errorf("missing field %q in preferences response: %s", k, body)
	}
	p := decodePrefs(t, body)
	if p.FontSize != 17 {
		t.Errorf("font_size = %d, want 17", p.FontSize)
	}
	if p.Theme != "light" {
		t.Errorf("theme = %q, want %q", p.Theme, "light")
	}
	if p.Level != "cet4" {
		t.Errorf("level = %q, want %q", p.Level, "cet4")
	}
}

func TestPreferencesPutThenGet(t *testing.T) {
	base := prefsServer(t)
	client := readerClient(t, base, "reader")

	resp, body := putJSON(t, client, base+"/api/preferences", map[string]any{
		"font_size": 24,
		"theme":     "dark-soft",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put preferences status %d: %s", resp.StatusCode, body)
	}
	p := decodePrefs(t, body)
	if p.FontSize != 24 {
		t.Errorf("put font_size = %d, want 24", p.FontSize)
	}
	if p.Theme != "dark-soft" {
		t.Errorf("put theme = %q, want %q", p.Theme, "dark-soft")
	}

	resp, body = get(t, client, base+"/api/preferences")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get preferences status %d: %s", resp.StatusCode, body)
	}
	p = decodePrefs(t, body)
	if p.FontSize != 24 {
		t.Errorf("get font_size = %d, want 24", p.FontSize)
	}
	if p.Theme != "dark-soft" {
		t.Errorf("get theme = %q, want %q", p.Theme, "dark-soft")
	}
}

func TestPreferencesPutPartialOnlyChangesGivenFields(t *testing.T) {
	base := prefsServer(t)
	client := readerClient(t, base, "reader")

	resp, body := putJSON(t, client, base+"/api/preferences", map[string]any{"font_size": 24})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put font_size status %d: %s", resp.StatusCode, body)
	}

	resp, body = putJSON(t, client, base+"/api/preferences", map[string]any{"theme": "sepia"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put theme status %d: %s", resp.StatusCode, body)
	}

	resp, body = get(t, client, base+"/api/preferences")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get preferences status %d: %s", resp.StatusCode, body)
	}
	p := decodePrefs(t, body)
	if p.FontSize != 24 {
		t.Errorf("font_size = %d, want 24 (unchanged by the theme-only update)", p.FontSize)
	}
	if p.Theme != "sepia" {
		t.Errorf("theme = %q, want %q", p.Theme, "sepia")
	}
}

func TestPreferencesPutEmptyBodyIsNoOp(t *testing.T) {
	base := prefsServer(t)
	client := readerClient(t, base, "reader")

	resp, body := putJSON(t, client, base+"/api/preferences", map[string]any{"font_size": 24, "theme": "dark"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put preferences status %d: %s", resp.StatusCode, body)
	}

	// An empty patch must leave every stored value alone.
	resp, body = putJSON(t, client, base+"/api/preferences", map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put empty patch status %d: %s", resp.StatusCode, body)
	}
	p := decodePrefs(t, body)
	if p.FontSize != 24 || p.Theme != "dark" {
		t.Errorf("empty patch changed the stored values: %+v", p)
	}

	resp, body = get(t, client, base+"/api/preferences")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get preferences status %d: %s", resp.StatusCode, body)
	}
	p = decodePrefs(t, body)
	if p.FontSize != 24 || p.Theme != "dark" {
		t.Errorf("empty patch changed the stored values: %+v", p)
	}
}

func TestPreferencesPutExplicitZeroIsRejected(t *testing.T) {
	base := prefsServer(t)
	client := readerClient(t, base, "reader")

	// An explicit zero is a value, not an absent field, so it must be
	// validated and rejected rather than silently treated as "not given".
	resp, body := putJSON(t, client, base+"/api/preferences", map[string]any{"font_size": 0})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("put font_size 0 status %d, want 400: %s", resp.StatusCode, body)
	}

	resp, body = get(t, client, base+"/api/preferences")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get preferences status %d: %s", resp.StatusCode, body)
	}
	p := decodePrefs(t, body)
	if p.FontSize != 17 {
		t.Errorf("font_size = %d, want 17 (the rejected zero must not be stored)", p.FontSize)
	}
}

func TestPreferencesAreIsolatedPerUser(t *testing.T) {
	base := prefsServer(t)
	alice := readerClient(t, base, "alice")
	bob := readerClient(t, base, "bob")

	resp, body := putJSON(t, alice, base+"/api/preferences", map[string]any{"font_size": 24, "theme": "dark"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("alice put preferences status %d: %s", resp.StatusCode, body)
	}

	resp, body = get(t, alice, base+"/api/preferences")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("alice get preferences status %d: %s", resp.StatusCode, body)
	}
	p := decodePrefs(t, body)
	if p.FontSize != 24 || p.Theme != "dark" {
		t.Errorf("alice preferences = %+v, want font_size 24 theme dark", p)
	}

	// Bob never touched his preferences, so he still sees the defaults.
	resp, body = get(t, bob, base+"/api/preferences")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bob get preferences status %d: %s", resp.StatusCode, body)
	}
	p = decodePrefs(t, body)
	if p.FontSize != 17 || p.Theme != "light" || p.Level != "cet4" {
		t.Errorf("bob preferences = %+v, want the defaults", p)
	}
}

func TestPreferencesRequiresLogin(t *testing.T) {
	base := prefsServer(t)

	resp, body := get(t, newClient(t), base+"/api/preferences")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated get preferences status %d: %s", resp.StatusCode, body)
	}

	resp, body = putJSON(t, newClient(t), base+"/api/preferences", map[string]any{"theme": "dark"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated put preferences status %d: %s", resp.StatusCode, body)
	}
}

func TestPreferencesPutRejectsInvalidValues(t *testing.T) {
	base := prefsServer(t)
	client := readerClient(t, base, "reader")

	cases := []struct {
		name string
		body map[string]any
	}{
		{"invalid level", map[string]any{"level": "banana"}},
		{"invalid theme", map[string]any{"theme": "rainbow"}},
		{"font size out of range", map[string]any{"font_size": 999}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := putJSON(t, client, base+"/api/preferences", tc.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("put %v status %d, want 400: %s", tc.body, resp.StatusCode, body)
			}

			// The rejected value must not have poisoned the stored row.
			resp, body = get(t, client, base+"/api/preferences")
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("get preferences status %d: %s", resp.StatusCode, body)
			}
			p := decodePrefs(t, body)
			if p.FontSize != 17 || p.Theme != "light" || p.Level != "cet4" {
				t.Errorf("preferences changed after rejected update: %+v", p)
			}
		})
	}
}

func TestIntegrationSetupLoginImportRead(t *testing.T) {
	appDB := importedAppDB(t)
	cfg := config.Config{DataDir: t.TempDir()}
	srv := httptest.NewServer(httpapi.New(cfg, appDB))
	defer srv.Close()
	client := newClient(t)

	// Unauthenticated me must be 401.
	if resp, body := get(t, client, srv.URL+"/api/auth/me"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated me status %d: %s", resp.StatusCode, body)
	}

	setupAdmin(t, client, srv.URL)
	login(t, client, srv.URL, "admin", "adminpw")

	if resp, body := get(t, client, srv.URL+"/api/auth/me"); resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated me status %d: %s", resp.StatusCode, body)
	}

	resp, body := postEpub(t, client, srv.URL+"/api/books/import", buildOneChapterEPUB(t))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import status %d: %s", resp.StatusCode, body)
	}
	var imported struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &imported); err != nil {
		t.Fatalf("decode import body %q: %v", body, err)
	}
	if imported.ID == 0 {
		t.Fatal("import returned zero book id")
	}

	resp, body = get(t, client, fmt.Sprintf("%s/api/books/%d", srv.URL, imported.ID))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("toc status %d: %s", resp.StatusCode, body)
	}
	var toc []struct {
		Index int    `json:"index"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal([]byte(body), &toc); err != nil {
		t.Fatalf("decode toc body %q: %v", body, err)
	}
	if len(toc) != 1 || toc[0].Title != "Chapter One" {
		t.Fatalf("toc = %+v, want one chapter titled %q", toc, "Chapter One")
	}

	resp, body = get(t, client, fmt.Sprintf("%s/api/books/%d/chapters/0", srv.URL, imported.ID))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chapter status %d: %s", resp.StatusCode, body)
	}
	var ch struct {
		Title string `json:"title"`
		HTML  string `json:"html"`
	}
	if err := json.Unmarshal([]byte(body), &ch); err != nil {
		t.Fatalf("decode chapter body %q: %v", body, err)
	}
	if !strings.Contains(ch.HTML, `data-l="gk"`) {
		t.Fatalf("chapter html missing data-l=\"gk\" span:\n%s", ch.HTML)
	}
}

func TestIntegrationReaderForbidden(t *testing.T) {
	appDB := importedAppDB(t)
	cfg := config.Config{DataDir: t.TempDir()}
	srv := httptest.NewServer(httpapi.New(cfg, appDB))
	defer srv.Close()

	admin := newClient(t)
	setupAdmin(t, admin, srv.URL)
	resp, body := postJSON(t, admin, srv.URL+"/api/admin/users", map[string]string{
		"username": "reader",
		"password": "readerpw",
		"role":     "reader",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create reader status %d: %s", resp.StatusCode, body)
	}

	reader := newClient(t)
	login(t, reader, srv.URL, "reader", "readerpw")

	resp, body = get(t, reader, srv.URL+"/api/admin/settings")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader settings status %d: %s", resp.StatusCode, body)
	}

	resp, body = postEpub(t, reader, srv.URL+"/api/books/import", buildOneChapterEPUB(t))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader import status %d: %s", resp.StatusCode, body)
	}
}

func TestIntegrationTranslateNotConfiguredAndSettingsMasking(t *testing.T) {
	appDB := importedAppDB(t)
	cfg := config.Config{DataDir: t.TempDir()}
	srv := httptest.NewServer(httpapi.New(cfg, appDB))
	defer srv.Close()
	client := newClient(t)

	setupAdmin(t, client, srv.URL)
	login(t, client, srv.URL, "admin", "adminpw")

	secret := "sk-verysecret1234"
	resp, body := putJSON(t, client, srv.URL+"/api/admin/settings", map[string]string{
		"deepseek_api_key": secret,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put settings status %d: %s", resp.StatusCode, body)
	}
	if strings.Contains(body, secret) {
		t.Fatalf("put settings response leaked key: %s", body)
	}

	// Only the DeepSeek key is set; the Volc keys are empty, so translate must
	// return 409 without ever calling upstream or leaking the stored key.
	resp, body = postJSON(t, client, srv.URL+"/api/translate", map[string]string{
		"sentence": "The truth is out there.",
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("translate status %d: %s", resp.StatusCode, body)
	}
	if strings.Contains(body, secret) {
		t.Fatalf("translate response leaked key: %s", body)
	}

	resp, body = get(t, client, srv.URL+"/api/admin/settings")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get settings status %d: %s", resp.StatusCode, body)
	}
	if strings.Contains(body, secret) {
		t.Fatalf("get settings response leaked key: %s", body)
	}
	var settings map[string]string
	if err := json.Unmarshal([]byte(body), &settings); err != nil {
		t.Fatalf("decode settings %q: %v", body, err)
	}
	if settings["deepseek_api_key"] != "••••••••1234" {
		t.Errorf("deepseek_api_key = %q, want masked suffix", settings["deepseek_api_key"])
	}
	if settings["volc_access_key"] != "" || settings["volc_secret_key"] != "" {
		t.Errorf("unset keys must be masked as empty, got access=%q secret=%q",
			settings["volc_access_key"], settings["volc_secret_key"])
	}
}

// setupStatusDTO mirrors the setup-status JSON shape.
type setupStatusDTO struct {
	NeedsSetup bool `json:"needs_setup"`
}

func TestSetupStatusOnEmptyDatabase(t *testing.T) {
	base, _ := testServer(t)

	resp, body := get(t, newClient(t), base+"/api/auth/setup-status")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup status %d: %s", resp.StatusCode, body)
	}
	var got setupStatusDTO
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode setup status body %q: %v", body, err)
	}
	if !got.NeedsSetup {
		t.Errorf("needs_setup = false, want true on an empty database: %s", body)
	}

	// The response carries that single boolean and nothing else.
	var fields map[string]any
	if err := json.Unmarshal([]byte(body), &fields); err != nil {
		t.Fatalf("decode setup status body %q: %v", body, err)
	}
	if len(fields) != 1 {
		t.Errorf("setup status must expose exactly one field, got %v", fields)
	}
	if _, ok := fields["needs_setup"]; !ok {
		t.Errorf("setup status response is missing needs_setup: %s", body)
	}
}

func TestSetupStatusAfterAdminCreated(t *testing.T) {
	base, _ := testServer(t)
	client := newClient(t)
	setupAdmin(t, client, base)

	resp, body := get(t, client, base+"/api/auth/setup-status")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup status %d: %s", resp.StatusCode, body)
	}
	var got setupStatusDTO
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode setup status body %q: %v", body, err)
	}
	if got.NeedsSetup {
		t.Errorf("needs_setup = true, want false once an administrator exists: %s", body)
	}
}

func TestSetupStatusNeedsNoLogin(t *testing.T) {
	base, _ := testServer(t)

	// A client that never logged in: the endpoint must answer instead of
	// demanding a session, because the frontend asks it before it knows
	// whether a session exists.
	resp, body := get(t, newClient(t), base+"/api/auth/setup-status")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unauthenticated setup status %d, want 200: %s", resp.StatusCode, body)
	}
}

func TestPutSettingsCanClearAKey(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)

	resp, body := putJSON(t, admin, base+"/api/admin/settings", map[string]string{
		"deepseek_api_key": "sk-secret1234",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put settings status %d: %s", resp.StatusCode, body)
	}

	// An explicitly empty value clears the key.
	resp, body = putJSON(t, admin, base+"/api/admin/settings", map[string]string{
		"deepseek_api_key": "",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear settings status %d: %s", resp.StatusCode, body)
	}

	resp, body = get(t, admin, base+"/api/admin/settings")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get settings status %d: %s", resp.StatusCode, body)
	}
	got := decodeSettings(t, body)
	if got["deepseek_api_key"] != "" {
		t.Errorf("deepseek_api_key = %q, want an empty value after clearing", got["deepseek_api_key"])
	}
}

func TestPutSettingsOmittedKeyIsUnchanged(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)

	resp, body := putJSON(t, admin, base+"/api/admin/settings", map[string]string{
		"deepseek_api_key": "sk-secret1234",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put settings status %d: %s", resp.StatusCode, body)
	}

	// A body that does not mention the key must leave it alone.
	resp, body = putJSON(t, admin, base+"/api/admin/settings", map[string]string{
		"volc_access_key": "ak-value",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put settings status %d: %s", resp.StatusCode, body)
	}

	resp, body = get(t, admin, base+"/api/admin/settings")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get settings status %d: %s", resp.StatusCode, body)
	}
	got := decodeSettings(t, body)
	if got["deepseek_api_key"] != "••••••••1234" {
		t.Errorf("deepseek_api_key = %q, want the masked original value", got["deepseek_api_key"])
	}
	if got["volc_access_key"] != "••••••••alue" {
		t.Errorf("volc_access_key = %q, want the masked new value", got["volc_access_key"])
	}
}

func TestPutSettingsNullValueIsUnchanged(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)

	resp, body := putJSON(t, admin, base+"/api/admin/settings", map[string]string{
		"deepseek_api_key": "sk-secret1234",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put settings status %d: %s", resp.StatusCode, body)
	}

	// An explicit null means "do not change", not "clear".
	resp, body = putJSON(t, admin, base+"/api/admin/settings", map[string]any{
		"deepseek_api_key": nil,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put null settings status %d: %s", resp.StatusCode, body)
	}

	resp, body = get(t, admin, base+"/api/admin/settings")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get settings status %d: %s", resp.StatusCode, body)
	}
	got := decodeSettings(t, body)
	if got["deepseek_api_key"] != "••••••••1234" {
		t.Errorf("deepseek_api_key = %q, want the masked original value", got["deepseek_api_key"])
	}
}

func TestDeleteUserCannotDeleteSelf(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)
	selfID := currentUserID(t, admin, base)

	resp, body := do(t, admin, "DELETE", fmt.Sprintf("%s/api/admin/users/%d", base, selfID), nil, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete self status %d, want 400: %s", resp.StatusCode, body)
	}

	// The account must still be there and still work.
	if !userExists(t, admin, base, "admin") {
		t.Error("the admin account disappeared after the refused self-delete")
	}
	still := newClient(t)
	login(t, still, base, "admin", "adminpw")
}

// TestDeleteUserCannotDeleteSoleAdmin pins the observable promise of the
// delete endpoint: the sole administrator of a deployment cannot be deleted.
// Over HTTP that refusal comes from the self-delete guard, because an
// administrator can only delete a *different* user. The last-admin rule lives
// in auth.DeleteUser, where it is enforced atomically.
func TestDeleteUserCannotDeleteSoleAdmin(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)
	reader := readerClient(t, base, "reader")
	readerID := currentUserID(t, reader, base)

	// A reader can be deleted: the guards only protect administrators.
	resp, body := do(t, admin, "DELETE", fmt.Sprintf("%s/api/admin/users/%d", base, readerID), nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete reader status %d, want 200: %s", resp.StatusCode, body)
	}
	if userExists(t, admin, base, "reader") {
		t.Error("the reader account is still listed after being deleted")
	}

	// The only administrator must not be deletable.
	selfID := currentUserID(t, admin, base)
	resp, body = do(t, admin, "DELETE", fmt.Sprintf("%s/api/admin/users/%d", base, selfID), nil, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete the sole admin status %d, want 400: %s", resp.StatusCode, body)
	}
	if n := adminCount(t, admin, base); n != 1 {
		t.Errorf("admin count = %d, want 1", n)
	}
	if !userExists(t, admin, base, "admin") {
		t.Error("the sole administrator disappeared after the refused delete")
	}
	still := newClient(t)
	login(t, still, base, "admin", "adminpw")
}

func TestDeleteUserCanDeleteAnotherAdminWhileOneRemains(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)
	createUser(t, admin, base, "admin2", "adminpw2", "admin")
	admin2 := newClient(t)
	login(t, admin2, base, "admin2", "adminpw2")
	admin2ID := currentUserID(t, admin2, base)

	// Two administrators exist, so removing one of them is allowed.
	resp, body := do(t, admin, "DELETE", fmt.Sprintf("%s/api/admin/users/%d", base, admin2ID), nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete second admin status %d, want 200: %s", resp.StatusCode, body)
	}
	if userExists(t, admin, base, "admin2") {
		t.Error("the second administrator is still listed after being deleted")
	}

	// Exactly one administrator is left and it still works.
	if n := adminCount(t, admin, base); n != 1 {
		t.Errorf("admin count = %d, want 1", n)
	}
	still := newClient(t)
	login(t, still, base, "admin", "adminpw")

	// The remaining administrator cannot delete itself either.
	selfID := currentUserID(t, admin, base)
	resp, body = do(t, admin, "DELETE", fmt.Sprintf("%s/api/admin/users/%d", base, selfID), nil, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete the remaining admin status %d, want 400: %s", resp.StatusCode, body)
	}
	if n := adminCount(t, admin, base); n != 1 {
		t.Errorf("admin count = %d, want 1", n)
	}
}

func TestDeleteUserReaderForbidden(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)
	reader := readerClient(t, base, "reader")
	readerID := currentUserID(t, reader, base)

	resp, body := do(t, reader, "DELETE", fmt.Sprintf("%s/api/admin/users/%d", base, readerID), nil, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader delete status %d, want 403: %s", resp.StatusCode, body)
	}
	if !userExists(t, admin, base, "reader") {
		t.Error("the reader account disappeared after the forbidden delete")
	}
}

func TestDeleteUserUnknownTarget(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)

	resp, body := do(t, admin, "DELETE", fmt.Sprintf("%s/api/admin/users/%d", base, 9999), nil, "")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete unknown user status %d, want 404: %s", resp.StatusCode, body)
	}
}

// importBook uploads the one-chapter EPUB through the admin API and returns
// the id of the imported book.
func importBook(t *testing.T, admin *http.Client, base string) int64 {
	t.Helper()
	resp, body := postEpub(t, admin, base+"/api/books/import", buildOneChapterEPUB(t))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import status %d: %s", resp.StatusCode, body)
	}
	var imported struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &imported); err != nil {
		t.Fatalf("decode import body %q: %v", body, err)
	}
	if imported.ID == 0 {
		t.Fatal("import returned zero book id")
	}
	return imported.ID
}

func TestChapterServesImagesFromStoredEPUB(t *testing.T) {
	base, appDB := testServer(t)
	admin := adminClient(t, base)
	id := importBook(t, admin, base)
	chapter := fmt.Sprintf("/api/books/%d/chapters/0", id)
	query := url.Values{"src": {"../images/diagram%20one.png"}}
	image := chapter + "/image?" + query.Encode()

	var storedHTML string
	if err := appDB.QueryRow("SELECT html FROM chapters WHERE book_id = ? AND idx = 0", id).Scan(&storedHTML); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(storedHTML, `src="../images/diagram%20one.png"`) {
		t.Fatal("stored chapter should still contain the original relative URL")
	}
	resp, body := get(t, admin, base+chapter)
	var rendered struct{ HTML string }
	if resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &rendered) != nil {
		t.Fatalf("chapter returned %d: %s", resp.StatusCode, body)
	}
	for _, attr := range []string{"src", "xlink:href"} {
		if !strings.Contains(rendered.HTML, attr+`="`+image+`"`) {
			t.Errorf("chapter is missing the rewritten %s", attr)
		}
	}

	resp, body = get(t, admin, base+image)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(body, "\x89PNG") {
		t.Fatalf("image returned %d (%s)", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	resp, _ = get(t, newClient(t), base+image)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated image request returned %d, want 401", resp.StatusCode)
	}
	for _, source := range []string{"chapter1.xhtml", "../images/missing.png"} {
		query.Set("src", source)
		resp, _ = get(t, admin, base+chapter+"/image?"+query.Encode())
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("request for %q returned %d, want 404", source, resp.StatusCode)
		}
	}
}

func TestLookupDistinguishesEmptyDictionaryFromUnknownWord(t *testing.T) {
	base, appDB := testServer(t)
	admin := adminClient(t, base)
	lookup := base + "/api/lookup?word=unknown"
	resp, body := get(t, admin, lookup)
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "dictionary not loaded") {
		t.Fatalf("empty dictionary returned %d: %s", resp.StatusCode, body)
	}
	if _, err := appDB.Exec("INSERT INTO words (word) VALUES ('truth')"); err != nil {
		t.Fatal(err)
	}
	resp, body = get(t, admin, lookup)
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "word not found") {
		t.Fatalf("unknown word returned %d: %s", resp.StatusCode, body)
	}
}

func TestReaderLookupHandlesApostrophesAndPreservesLemmas(t *testing.T) {
	base, appDB := testServer(t)
	admin := adminClient(t, base)
	if _, err := appDB.Exec(`
		INSERT INTO words (word) VALUES
			('painter'), ('it'), ('it''s'), ('he'), ('don''t'), ('rock’n’roll'), ('let''s'), ('acknowledge');
		INSERT INTO lemma_index (surface, base) VALUES
			('painter', 'painter'), ('it', 'it'), ('it''s', 'it''s'), ('he', 'he'),
			('don''t', 'don''t'), ('rock’n’roll', 'rock’n’roll'), ('let''s', 'let''s'),
			('acknowledging', 'acknowledge');`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		surface, word string
		suffixRemoved bool
	}{
		{"Painter's", "painter", true},
		{"painter’s", "painter", true},
		{"it's", "it's", false},
		{"It’s", "it's", false},
		{"he's", "", false},
		{"don’t", "don't", false},
		{"rock'n'roll", "rock’n’roll", false},
		{"let’s", "let's", false},
		{"acknowledging", "acknowledge", false},
	} {
		t.Run(tc.surface, func(t *testing.T) {
			resp, body := get(t, admin, base+"/api/lookup?word="+url.QueryEscape(tc.surface))
			if tc.word == "" {
				if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "word not found") {
					t.Fatalf("expected a dictionary miss, got %d: %s", resp.StatusCode, body)
				}
				return
			}
			var entry struct {
				Word          string `json:"word"`
				SuffixRemoved *bool  `json:"suffix_removed"`
			}
			if resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &entry) != nil {
				t.Fatalf("expected a dictionary entry, got %d: %s", resp.StatusCode, body)
			}
			if entry.Word != tc.word || (entry.SuffixRemoved != nil) != tc.suffixRemoved ||
				(entry.SuffixRemoved != nil && !*entry.SuffixRemoved) {
				t.Fatalf("expected %q with suffix_removed=%v, got %s", tc.word, tc.suffixRemoved, body)
			}
		})
	}
}

func TestBundledDictionaryServesLookupAndAnnotatesNewBooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prepared words.db")
	writable, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := ecdict.Import(writable, newECDict(t)); err != nil {
		writable.Close()
		t.Fatal(err)
	}
	if err := writable.Close(); err != nil {
		t.Fatal(err)
	}
	dictionary, err := ecdict.OpenPrepared(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dictionary.Close() })

	appDB := newAppDB(t)
	server := httptest.NewServer(httpapi.NewWithDictionary(config.Config{DataDir: t.TempDir()}, appDB, dictionary))
	t.Cleanup(server.Close)
	admin := adminClient(t, server.URL)
	resp, body := get(t, admin, server.URL+"/api/lookup?word=truth")
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"levels":["gk"]`) {
		t.Fatalf("bundled lookup returned %d: %s", resp.StatusCode, body)
	}
	id := importBook(t, admin, server.URL)
	var html string
	if err := appDB.QueryRow("SELECT html FROM chapters WHERE book_id = ?", id).Scan(&html); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `data-w="truth" data-l="gk"`) {
		t.Fatal("imported chapter is missing the vocabulary level")
	}
	var words int
	if err := appDB.QueryRow("SELECT COUNT(*) FROM words").Scan(&words); err != nil || words != 0 {
		t.Fatalf("application dictionary table has %d words, err = %v", words, err)
	}
	if _, err := dictionary.Exec("DELETE FROM words"); err == nil {
		t.Fatal("bundled dictionary connection allowed a write")
	}
}

// bookListDTO mirrors one entry of the book list response.
type bookListDTO struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Author      string  `json:"author"`
	HasCover    bool    `json:"has_cover"`
	ChapterIdx  int     `json:"chapter_idx"`
	SentenceIdx int     `json:"sentence_idx"`
	Percent     float64 `json:"percent"`
}

// listBooks decodes the book list response into its DTOs.
func listBooks(t *testing.T, client *http.Client, base string) []bookListDTO {
	t.Helper()
	resp, body := get(t, client, base+"/api/books")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list books status %d: %s", resp.StatusCode, body)
	}
	var out []bookListDTO
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode books body %q: %v", body, err)
	}
	return out
}

func TestListBooksIncludesUserProgress(t *testing.T) {
	base, appDB := testServer(t)
	admin := adminClient(t, base)
	bookID := importBook(t, admin, base)
	adminID := currentUserID(t, admin, base)

	if err := progress.Set(appDB, adminID, bookID, progress.Progress{
		ChapterIdx:  2,
		SentenceIdx: 30,
		Percent:     42.5,
	}); err != nil {
		t.Fatalf("progress.Set: %v", err)
	}

	books := listBooks(t, admin, base)
	if len(books) != 1 {
		t.Fatalf("got %d books, want 1", len(books))
	}
	b := books[0]
	if b.ChapterIdx != 2 || b.SentenceIdx != 30 || b.Percent != 42.5 {
		t.Errorf("book progress = chapter %d sentence %d percent %v, want chapter 2 sentence 30 percent 42.5",
			b.ChapterIdx, b.SentenceIdx, b.Percent)
	}
}

func TestListBooksProgressIsZeroWhenNone(t *testing.T) {
	base, _ := testServer(t)
	admin := adminClient(t, base)
	importBook(t, admin, base)

	resp, body := get(t, admin, base+"/api/books")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list books status %d: %s", resp.StatusCode, body)
	}

	// The progress fields must be present, not missing or null: the frontend
	// renders a progress bar straight from them.
	var raw []map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("decode books body %q: %v", body, err)
	}
	if len(raw) != 1 {
		t.Fatalf("got %d books, want 1", len(raw))
	}
	for _, k := range []string{"chapter_idx", "sentence_idx", "percent"} {
		v, ok := raw[0][k]
		if !ok {
			t.Errorf("book list entry is missing the %q field: %s", k, body)
			continue
		}
		if v == nil {
			t.Errorf("book list entry has a null %q field: %s", k, body)
			continue
		}
		if f, ok := v.(float64); !ok || f != 0 {
			t.Errorf("book list entry %q = %v, want 0", k, v)
		}
	}
}

func TestListBooksProgressIsPerUser(t *testing.T) {
	base, appDB := testServer(t)
	admin := adminClient(t, base)
	bookID := importBook(t, admin, base)
	alice := readerClient(t, base, "alice")
	bob := readerClient(t, base, "bob")
	aliceID := currentUserID(t, alice, base)

	if err := progress.Set(appDB, aliceID, bookID, progress.Progress{
		ChapterIdx:  1,
		SentenceIdx: 5,
		Percent:     50,
	}); err != nil {
		t.Fatalf("progress.Set: %v", err)
	}

	aliceBooks := listBooks(t, alice, base)
	if len(aliceBooks) != 1 {
		t.Fatalf("alice got %d books, want 1", len(aliceBooks))
	}
	if aliceBooks[0].Percent != 50 || aliceBooks[0].ChapterIdx != 1 || aliceBooks[0].SentenceIdx != 5 {
		t.Errorf("alice progress = chapter %d sentence %d percent %v, want chapter 1 sentence 5 percent 50",
			aliceBooks[0].ChapterIdx, aliceBooks[0].SentenceIdx, aliceBooks[0].Percent)
	}

	bobBooks := listBooks(t, bob, base)
	if len(bobBooks) != 1 {
		t.Fatalf("bob got %d books, want 1", len(bobBooks))
	}
	if bobBooks[0].Percent != 0 || bobBooks[0].ChapterIdx != 0 || bobBooks[0].SentenceIdx != 0 {
		t.Errorf("bob progress = chapter %d sentence %d percent %v, want all zeros",
			bobBooks[0].ChapterIdx, bobBooks[0].SentenceIdx, bobBooks[0].Percent)
	}
}

func TestExplainResponseShape(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": "【结构】这是主谓宾结构。\n【搭配】depend on 依赖"}},
			},
		})
	}))
	t.Cleanup(upstream.Close)
	oldBaseURL := ai.BaseURL
	ai.BaseURL = upstream.URL
	t.Cleanup(func() { ai.BaseURL = oldBaseURL })

	base, _ := testServer(t)
	admin := adminClient(t, base)

	resp, body := putJSON(t, admin, base+"/api/admin/settings", map[string]string{
		"deepseek_api_key": "sk-test",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put settings status %d: %s", resp.StatusCode, body)
	}

	resp, body = postJSON(t, admin, base+"/api/explain", map[string]string{
		"sentence": "It depends on you.",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("explain status %d: %s", resp.StatusCode, body)
	}

	// The frontend depends on exactly these two fields; the old explanation
	// field must not appear.
	var fields map[string]any
	if err := json.Unmarshal([]byte(body), &fields); err != nil {
		t.Fatalf("decode explain body %q: %v", body, err)
	}
	if len(fields) != 2 {
		t.Errorf("explain response must have exactly structure and collocations, got %s", body)
	}
	if got := fields["structure"]; got != "这是主谓宾结构。" {
		t.Errorf("structure = %v, want %q", got, "这是主谓宾结构。")
	}
	if got := fields["collocations"]; got != "depend on 依赖" {
		t.Errorf("collocations = %v, want %q", got, "depend on 依赖")
	}
	if _, ok := fields["explanation"]; ok {
		t.Errorf("explain response must not contain explanation: %s", body)
	}
}
