package httpapi

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"openread/internal/books"
	"openread/internal/epub"
	"openread/internal/preferences"
	"openread/internal/progress"
	"openread/internal/settings"
)

// SecretStore keeps local provider credentials outside SQLite.
type SecretStore interface {
	Load() (string, error)
	Save(string) error
}

type LocalOptions struct {
	Host, Token, Assets, Books, Staging string
	Secrets                             SecretStore
	ObserveRequests                     bool
}

type localConfig struct {
	LocalOptions
	importMu   sync.Mutex
	settingsMu sync.Mutex
}

// NewLocal assembles the standalone routes. Accounts and cookies are handled
// exclusively by the self-hosted router.
func NewLocal(db, dictionary *sql.DB, options LocalOptions) http.Handler {
	s := &server{db: db, dictionary: dictionary, local: &localConfig{LocalOptions: options}}
	mux := http.NewServeMux()
	s.registerReading(mux)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("/", s.handleLocalSPA)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != options.Host || r.URL.Path != path.Clean(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if options.ObserveRequests {
				switch {
				case strings.HasPrefix(r.URL.Path, "/api/auth/"):
					log.Print("openread-acceptance: auth API request")
				case r.URL.Path == "/api/translate":
					log.Print("openread-acceptance: translation API request")
				}
			}
			w.Header().Set("Cache-Control", "no-store")
			if options.Token == "" || subtle.ConstantTimeCompare([]byte(options.Token), []byte(r.Header.Get("X-OpenRead-Token"))) != 1 {
				writeError(w, http.StatusUnauthorized, "local access required")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != "http://"+options.Host {
				writeError(w, http.StatusForbidden, "unexpected origin")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *server) handleLocalSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" || !strings.HasPrefix(name, "assets/") {
		name = "index.html"
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src blob:; font-src 'self'; base-uri 'none'; object-src 'none'; form-action 'none'; frame-ancestors 'none'")
	}
	file, err := os.Open(filepath.Join(s.local.Assets, name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s *server) reader(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if s.local != nil {
		return 0, true
	}
	user, ok := requireUser(w, r)
	return user.ID, ok
}

func (s *server) manager(w http.ResponseWriter, r *http.Request) bool {
	if s.local != nil {
		return true
	}
	_, ok := requireAdmin(w, r)
	return ok
}

func (s *server) bookRoot() string {
	if s.local != nil {
		return s.local.Books
	}
	return ""
}

func (s *server) getProgress(userID, bookID int64) (progress.Progress, error) {
	if s.local != nil {
		return progress.GetLocal(s.db, bookID)
	}
	return progress.Get(s.db, userID, bookID)
}

func (s *server) setProgress(userID, bookID int64, position progress.Progress) error {
	if s.local != nil {
		return progress.SetLocal(s.db, bookID, position)
	}
	return progress.Set(s.db, userID, bookID, position)
}

func (s *server) getPreferences(userID int64) (preferences.Preferences, error) {
	if s.local != nil {
		return preferences.GetLocal(s.db)
	}
	return preferences.Get(s.db, userID)
}

func (s *server) setPreferences(userID int64, values preferences.Preferences) error {
	if s.local != nil {
		return preferences.SetLocal(s.db, values)
	}
	return preferences.Set(s.db, userID, values)
}

func (s *server) readSettings() map[string]string {
	if s.local != nil {
		s.local.settingsMu.Lock()
		defer s.local.settingsMu.Unlock()
		return s.local.loadSettings()
	}
	values := make(map[string]string, len(settingKeys))
	for _, key := range settingKeys {
		values[key], _ = settings.Get(s.db, key)
	}
	return values
}

func (l *localConfig) loadSettings() map[string]string {
	values := map[string]string{}
	if raw, err := l.Secrets.Load(); err == nil && raw != "" {
		if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
			return map[string]string{}
		}
	}
	return values
}

func (l *localConfig) updateSettings(patch map[string]*string) error {
	l.settingsMu.Lock()
	defer l.settingsMu.Unlock()
	values := l.loadSettings()
	for _, key := range settingKeys {
		if value := patch[key]; value != nil {
			if *value == "" {
				delete(values, key)
			} else {
				values[key] = *value
			}
		}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return l.Secrets.Save(string(data))
}

func (s *server) importLocal(w http.ResponseWriter, r *http.Request) {
	const maxEPUB = 64 << 20
	if !s.local.importMu.TryLock() {
		writeError(w, http.StatusConflict, "正在导入另一本书。")
		return
	}
	defer s.local.importMu.Unlock()
	r.Body = http.MaxBytesReader(w, r.Body, maxEPUB+(64<<10))
	multipart, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "缺少 EPUB 文件。")
		return
	}
	file, err := multipart.NextPart()
	if err != nil || file.FormName() != "file" || file.FileName() == "" {
		localImportError(w, err)
		return
	}
	staged, err := os.CreateTemp(s.local.Staging, "upload-*.epub")
	if err != nil {
		localImportError(w, err)
		return
	}
	defer os.Remove(staged.Name())
	size, copyErr := io.Copy(staged, io.LimitReader(file, maxEPUB+1))
	closeErr := staged.Close()
	if size > maxEPUB {
		localImportError(w, epub.ErrImportLimit)
		return
	}
	if err := errors.Join(copyErr, closeErr); err != nil {
		localImportError(w, err)
		return
	}
	if _, err := multipart.NextPart(); !errors.Is(err, io.EOF) {
		localImportError(w, err)
		return
	}
	id, err := books.ImportLocal(r.Context(), s.db, s.dictionary, staged.Name(), s.local.Books)
	if err != nil {
		localImportError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

func localImportError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, epub.ErrImportLimit), errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "EPUB 超过导入上限。")
	case errors.Is(err, syscall.ENOSPC):
		writeError(w, http.StatusInsufficientStorage, "存储空间不足，请释放空间后重试。")
	default:
		writeError(w, http.StatusBadRequest, "无法导入 EPUB，请检查文件后重试。")
	}
}
