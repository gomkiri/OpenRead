// Package httpapi wires the service packages into an HTTP server: JSON API
// routes, the healthz probe, and a static/SPA fallback for the frontend.
package httpapi

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"openread/internal/ai"
	"openread/internal/config"
)

// spaDir is the directory served by the SPA fallback. The Phase-2 frontend
// builds its production assets here.
const spaDir = "web/dist"

// server carries the dependencies shared by every handler.
type server struct {
	cfg        config.Config
	db         *sql.DB
	dictionary *sql.DB
	local      *localConfig
	prefsMu    sync.Mutex
}

// New builds the full HTTP handler: every /api route, /healthz, and the SPA
// fallback for non-/api paths. It also applies the config-derived values to the
// ai package (base URL and model); the DeepSeek/Volc API keys are read from the
// settings table at request time, never from config.
func New(cfg config.Config, db *sql.DB) http.Handler {
	return NewWithDictionary(cfg, db, db)
}

// NewWithDictionary uses a separate read-only word index for lookups and EPUB annotation.
func NewWithDictionary(cfg config.Config, db, dictionary *sql.DB) http.Handler {
	if cfg.DeepSeekBaseURL != "" {
		ai.BaseURL = cfg.DeepSeekBaseURL
	}
	if cfg.DeepSeekModel != "" {
		ai.Model = cfg.DeepSeekModel
	}

	s := &server{cfg: cfg, db: db, dictionary: dictionary}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/auth/setup", s.handleSetup)
	mux.HandleFunc("GET /api/auth/setup-status", s.handleSetupStatus)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.handleMe)

	s.registerReading(mux)

	mux.HandleFunc("GET /api/admin/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/admin/settings", s.handlePutSettings)
	mux.HandleFunc("GET /api/admin/users", s.handleListUsers)
	mux.HandleFunc("POST /api/admin/users", s.handleCreateUser)
	mux.HandleFunc("DELETE /api/admin/users/{id}", s.handleDeleteUser)

	mux.HandleFunc("GET /healthz", s.handleHealthz)

	mux.HandleFunc("/", s.handleSPA)

	return s.authMiddleware(mux)
}

func (s *server) registerReading(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/books", s.handleListBooks)
	mux.HandleFunc("POST /api/books/import", s.handleImportBook)
	mux.HandleFunc("DELETE /api/books/{id}", s.handleDeleteBook)
	mux.HandleFunc("GET /api/books/{id}", s.handleBookTOC)
	mux.HandleFunc("GET /api/books/{id}/chapters/{idx}", s.handleChapter)
	mux.HandleFunc("GET /api/books/{id}/chapters/{idx}/image", s.handleChapterImage)
	mux.HandleFunc("GET /api/books/{id}/cover", s.handleCover)
	mux.HandleFunc("GET /api/books/{id}/progress", s.handleGetProgress)
	mux.HandleFunc("PUT /api/books/{id}/progress", s.handlePutProgress)

	mux.HandleFunc("GET /api/preferences", s.handleGetPreferences)
	mux.HandleFunc("PUT /api/preferences", s.handlePutPreferences)

	mux.HandleFunc("GET /api/lookup", s.handleLookup)
	mux.HandleFunc("POST /api/translate", s.handleTranslate)
	mux.HandleFunc("POST /api/explain", s.handleExplain)
}

func (s *server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

// handleSPA serves static assets from spaDir and falls back to index.html for
// unknown non-/api GET paths. /api paths that no route matched are 404s, never
// index.html. Directory listings are disabled by only serving regular files.
func (s *server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}

	// Resolve the requested path inside spaDir. filepath.Join discards a
	// leading slash and Clean collapses any "..", so the result always stays
	// rooted at spaDir (no path traversal).
	name := filepath.Join(spaDir, filepath.Clean("/"+r.URL.Path))

	// Only serve regular files; directories and missing paths fall back to
	// index.html (which is what SPA deep links need). This also disables the
	// directory listing http.FileServer would otherwise emit.
	if info, err := os.Stat(name); err == nil && !info.IsDir() {
		http.ServeFile(w, r, name)
		return
	}

	http.ServeFile(w, r, filepath.Join(spaDir, "index.html"))
}
