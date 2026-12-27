package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptrace"
	"os"
	"strconv"
	"strings"

	"openread/internal/ai"
	"openread/internal/auth"
	"openread/internal/books"
	"openread/internal/ecdict"
	"openread/internal/epub"
	"openread/internal/preferences"
	"openread/internal/progress"
	"openread/internal/settings"
	"openread/internal/translate"
)

// maskPrefix is prepended to the last four characters of a secret so the
// frontend can show that a key is configured without ever receiving it.
const maskPrefix = "••••••••"

// maskSecret never returns a key's plaintext: empty stays empty, otherwise it
// returns maskPrefix plus the last four characters.
func maskSecret(v string) string {
	if v == "" {
		return ""
	}
	if len(v) <= 4 {
		return maskPrefix
	}
	return maskPrefix + v[len(v)-4:]
}

// --- response DTOs (stable JSON shapes decoupled from service structs) ---

type bookMetaDTO struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	HasCover bool   `json:"has_cover"`
	// The caller's own reading position for this book. A user without a
	// progress row gets zeros, never a missing field.
	ChapterIdx  int     `json:"chapter_idx"`
	SentenceIdx int     `json:"sentence_idx"`
	Percent     float64 `json:"percent"`
}

type chapterMetaDTO struct {
	Index int    `json:"index"`
	Title string `json:"title"`
}

type chapterDTO struct {
	Title string `json:"title"`
	HTML  string `json:"html"`
}

type userDTO struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type wordDTO struct {
	Word          string   `json:"word"`
	Phonetic      string   `json:"phonetic"`
	Definition    string   `json:"definition"`
	Translation   string   `json:"translation"`
	Levels        []string `json:"levels"`
	SuffixRemoved bool     `json:"suffix_removed,omitempty"`
}

type progressDTO struct {
	ChapterIdx  int     `json:"chapter_idx"`
	SentenceIdx int     `json:"sentence_idx"`
	Percent     float64 `json:"percent"`
}

// preferencesDTO is the preferences response shape. It is decoupled from the
// service struct on purpose: a field added to preferences.Preferences must not
// silently change the API response.
type preferencesDTO struct {
	FontSize   int     `json:"font_size"`
	LineHeight float64 `json:"line_height"`
	ParaGap    float64 `json:"para_gap"`
	PageWidth  float64 `json:"page_width"`
	Theme      string  `json:"theme"`
	Level      string  `json:"level"`
}

// preferencesDTOOf converts a service preferences value into its DTO.
func preferencesDTOOf(p preferences.Preferences) preferencesDTO {
	return preferencesDTO{
		FontSize:   p.FontSize,
		LineHeight: p.LineHeight,
		ParaGap:    p.ParaGap,
		PageWidth:  p.PageWidth,
		Theme:      p.Theme,
		Level:      p.Level,
	}
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decodeJSON decodes a JSON request body (capped at 1 MiB). It never leaks
// decode details to the caller; handlers translate any error into a 400.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(v)
}

func pathID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

func pathIdx(r *http.Request) (int, error) {
	return strconv.Atoi(r.PathValue("idx"))
}

// --- auth ---

func (s *server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	token, err := auth.SetupAdmin(s.db, req.Username, req.Password)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			writeError(w, http.StatusConflict, "admin already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "setup failed")
		return
	}
	setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleSetupStatus reports whether the deployment still needs its first
// administrator. It requires no login: the frontend asks it before showing
// either the setup or the login page.
func (s *server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	count, err := auth.UsersCount(s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "check setup status failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needs_setup": count == 0})
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	token, err := auth.Login(s.db, req.Username, req.Password)
	if err != nil {
		if strings.Contains(err.Error(), "invalid username or password") {
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}
	setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		// The auth package has no logout function; delete the session row
		// directly so the token stops working immediately.
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token = ?`, c.Value)
	}
	clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, userDTO{ID: u.ID, Username: u.Username, Role: u.Role})
}

// --- books ---

func (s *server) handleListBooks(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.reader(w, r)
	if !ok {
		return
	}
	metas, err := books.List(s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list books failed")
		return
	}
	out := make([]bookMetaDTO, len(metas))
	for i, m := range metas {
		out[i] = bookMetaDTO{ID: m.ID, Title: m.Title, Author: m.Author, HasCover: m.HasCover}
		// The progress of the caller, not of every user: the books package
		// stays unaware of the progress package.
		p, err := s.getProgress(userID, m.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "read progress failed")
			return
		}
		out[i].ChapterIdx = p.ChapterIdx
		out[i].SentenceIdx = p.SentenceIdx
		out[i].Percent = p.Percent
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handleImportBook(w http.ResponseWriter, r *http.Request) {
	if !s.manager(w, r) {
		return
	}
	if s.local != nil {
		s.importLocal(w, r)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing file field")
		return
	}
	defer file.Close()

	tmp, err := os.CreateTemp("", "openread-import-*.epub")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create temp file failed")
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) // best-effort cleanup

	if _, err := io.Copy(tmp, file); err != nil {
		_ = tmp.Close()
		writeError(w, http.StatusInternalServerError, "save upload failed")
		return
	}
	if err := tmp.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "save upload failed")
		return
	}

	id, err := books.ImportWithDictionary(s.db, s.dictionary, tmpPath, s.cfg.DataDir)
	if err != nil {
		writeError(w, http.StatusBadRequest, "import failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

func (s *server) handleDeleteBook(w http.ResponseWriter, r *http.Request) {
	if !s.manager(w, r) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	if err := books.DeleteIn(s.db, s.bookRoot(), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "book not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleBookTOC(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.reader(w, r); !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	toc, err := books.TOC(s.db, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "read toc failed")
		return
	}
	if len(toc) == 0 {
		writeError(w, http.StatusNotFound, "book not found")
		return
	}
	out := make([]chapterMetaDTO, len(toc))
	for i, m := range toc {
		out[i] = chapterMetaDTO{Index: m.Index, Title: m.Title}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handleChapter(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.reader(w, r); !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	idx, err := pathIdx(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid chapter index")
		return
	}
	ch, err := books.ChapterIn(s.db, s.bookRoot(), id, idx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "chapter not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "read chapter failed")
		return
	}
	writeJSON(w, http.StatusOK, chapterDTO{Title: ch.Title, HTML: ch.HTML})
}

func (s *server) handleCover(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.reader(w, r); !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	data, err := books.CoverIn(s.db, s.bookRoot(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "book not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "read cover failed")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusNotFound, "no cover")
		return
	}
	mediaType := epub.ImageType(data)
	if mediaType == "" {
		writeError(w, http.StatusNotFound, "unsupported cover image")
		return
	}
	writeImage(w, data, mediaType)
}

func (s *server) handleChapterImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.reader(w, r); !ok {
		return
	}
	id, idErr := pathID(r)
	idx, idxErr := pathIdx(r)
	if idErr != nil || idxErr != nil {
		writeError(w, http.StatusBadRequest, "invalid book or chapter")
		return
	}
	data, mediaType, err := books.ChapterImageIn(s.db, s.bookRoot(), id, idx, r.URL.Query().Get("src"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "image not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "read image failed")
		return
	}
	writeImage(w, data, mediaType)
}

func writeImage(w http.ResponseWriter, data []byte, mediaType string) {
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *server) handleGetProgress(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.reader(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	p, err := s.getProgress(userID, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "read progress failed")
		return
	}
	writeJSON(w, http.StatusOK, progressDTO{ChapterIdx: p.ChapterIdx, SentenceIdx: p.SentenceIdx, Percent: p.Percent})
}

func (s *server) handlePutProgress(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.reader(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	var req progressDTO
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	toc, err := books.TOC(s.db, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "read toc failed")
		return
	}
	if len(toc) == 0 {
		writeError(w, http.StatusNotFound, "book not found")
		return
	}
	p := progress.Clamp(progress.Progress{
		ChapterIdx:  req.ChapterIdx,
		SentenceIdx: req.SentenceIdx,
		Percent:     req.Percent,
	}, len(toc))
	if err := s.setProgress(userID, id, p); err != nil {
		writeError(w, http.StatusInternalServerError, "save progress failed")
		return
	}
	writeJSON(w, http.StatusOK, progressDTO{ChapterIdx: p.ChapterIdx, SentenceIdx: p.SentenceIdx, Percent: p.Percent})
}

// --- preferences ---

// preferencesPatch is the PUT body. Every field is a pointer so an absent
// field can be told apart from one explicitly set to its zero value: only the
// fields present in the request are overwritten.
type preferencesPatch struct {
	FontSize   *int     `json:"font_size"`
	LineHeight *float64 `json:"line_height"`
	ParaGap    *float64 `json:"para_gap"`
	PageWidth  *float64 `json:"page_width"`
	Theme      *string  `json:"theme"`
	Level      *string  `json:"level"`
}

// handleGetPreferences returns the caller's preferences. A user without a
// stored row gets the defaults.
func (s *server) handleGetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.reader(w, r)
	if !ok {
		return
	}
	p, err := s.getPreferences(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "read preferences failed")
		return
	}
	writeJSON(w, http.StatusOK, preferencesDTOOf(p))
}

// handlePutPreferences applies a partial update: the current preferences are
// read first, the fields present in the body overwrite them, and the result is
// stored.
func (s *server) handlePutPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.reader(w, r)
	if !ok {
		return
	}
	s.prefsMu.Lock()
	defer s.prefsMu.Unlock()
	var patch preferencesPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	p, err := s.getPreferences(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "read preferences failed")
		return
	}
	if patch.FontSize != nil {
		p.FontSize = *patch.FontSize
	}
	if patch.LineHeight != nil {
		p.LineHeight = *patch.LineHeight
	}
	if patch.ParaGap != nil {
		p.ParaGap = *patch.ParaGap
	}
	if patch.PageWidth != nil {
		p.PageWidth = *patch.PageWidth
	}
	if patch.Theme != nil {
		p.Theme = *patch.Theme
	}
	if patch.Level != nil {
		p.Level = *patch.Level
	}
	if err := s.setPreferences(userID, p); err != nil {
		// The service validates the allowed sets and ranges. A rejected value
		// must not poison the stored row, so report it as a bad request.
		if errors.Is(err, preferences.ErrInvalidTheme) ||
			errors.Is(err, preferences.ErrInvalidLevel) ||
			errors.Is(err, preferences.ErrInvalidRange) {
			writeError(w, http.StatusBadRequest, "invalid preference value")
			return
		}
		writeError(w, http.StatusInternalServerError, "save preferences failed")
		return
	}
	writeJSON(w, http.StatusOK, preferencesDTOOf(p))
}

// --- dictionary / translate / explain ---

func (s *server) handleLookup(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.reader(w, r); !ok {
		return
	}
	wi, err := ecdict.LookupReader(r.Context(), s.dictionary, r.URL.Query().Get("word"))
	if err != nil {
		if err != sql.ErrNoRows {
			writeError(w, http.StatusInternalServerError, "read dictionary failed")
			return
		}
		var loaded bool
		if err := s.dictionary.QueryRowContext(r.Context(), "SELECT EXISTS (SELECT 1 FROM words)").Scan(&loaded); err != nil {
			writeError(w, http.StatusInternalServerError, "read dictionary failed")
			return
		}
		if !loaded {
			writeError(w, http.StatusNotFound, "dictionary not loaded")
			return
		}
		writeError(w, http.StatusNotFound, "word not found")
		return
	}
	writeJSON(w, http.StatusOK, wordDTO{
		Word:          wi.Word,
		Phonetic:      wi.Phonetic,
		Definition:    wi.Definition,
		Translation:   wi.Translation,
		Levels:        wi.Levels,
		SuffixRemoved: wi.SuffixRemoved,
	})
}

func (s *server) handleTranslate(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.reader(w, r); !ok {
		return
	}
	var req struct {
		Sentence string `json:"sentence"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	keys := s.readSettings()
	accessKey, secretKey := keys[settings.KeyVolcAccess], keys[settings.KeyVolcSecret]
	ctx := r.Context()
	if s.local != nil && s.local.ObserveRequests {
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				log.Print("openread-acceptance: translation upstream request")
			}
		}})
	}
	result, err := translate.Translate(ctx, s.db, accessKey, secretKey, req.Sentence)
	if err != nil {
		if errors.Is(err, translate.ErrNotConfigured) {
			writeError(w, http.StatusConflict, "translation not configured")
			return
		}
		writeError(w, http.StatusBadGateway, "translation failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"translation": result})
}

func (s *server) handleExplain(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.reader(w, r); !ok {
		return
	}
	var req struct {
		Sentence string `json:"sentence"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	key := s.readSettings()[settings.KeyDeepSeek]
	result, err := ai.Explain(r.Context(), s.db, key, req.Sentence)
	if err != nil {
		if errors.Is(err, ai.ErrNotConfigured) {
			writeError(w, http.StatusConflict, "explanation not configured")
			return
		}
		writeError(w, http.StatusBadGateway, "explanation failed")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// --- admin settings ---

var settingKeys = []string{settings.KeyDeepSeek, settings.KeyVolcAccess, settings.KeyVolcSecret}

func (s *server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	if !s.manager(w, r) {
		return
	}
	values := s.readSettings()
	out := make(map[string]string, len(settingKeys))
	for _, k := range settingKeys {
		out[k] = maskSecret(values[k])
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	if !s.manager(w, r) {
		return
	}
	// Every value is a pointer so an absent key can be told apart from one
	// explicitly set to the empty string: an empty value clears the setting,
	// while an absent or null one leaves it alone.
	var req map[string]*string
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if s.local != nil {
		if err := s.local.updateSettings(req); err != nil {
			writeError(w, http.StatusInternalServerError, "save setting failed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	for _, k := range settingKeys {
		v, ok := req[k]
		if !ok || v == nil {
			// The key was not mentioned (or explicitly null): leave it alone.
			continue
		}
		if err := settings.Set(s.db, k, *v); err != nil {
			writeError(w, http.StatusInternalServerError, "save setting failed")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- admin users ---

func (s *server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	rows, err := s.db.Query(`SELECT id, username, role FROM users ORDER BY id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list users failed")
		return
	}
	defer rows.Close()

	// A non-nil slice: a nil []userDTO would serialize as JSON null, and the
	// frontend expects an array.
	users := make([]userDTO, 0, 4)
	for rows.Next() {
		var u userDTO
		if err := rows.Scan(&u.ID, &u.Username, &u.Role); err != nil {
			writeError(w, http.StatusInternalServerError, "list users failed")
			return
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "list users failed")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := auth.CreateUser(s.db, req.Username, req.Password, req.Role); err != nil {
		writeError(w, http.StatusBadRequest, "invalid user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	u, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	// The rules (no self-delete, no deleting the last administrator) live in
	// the auth package, where they are enforced atomically.
	err = auth.DeleteUser(s.db, u.ID, id)
	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			writeError(w, http.StatusNotFound, "user not found")
		case errors.Is(err, auth.ErrDeleteSelf):
			writeError(w, http.StatusBadRequest, "cannot delete your own account")
		case errors.Is(err, auth.ErrDeleteLastAdmin):
			writeError(w, http.StatusBadRequest, "cannot delete the last administrator")
		default:
			writeError(w, http.StatusInternalServerError, "delete user failed")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
