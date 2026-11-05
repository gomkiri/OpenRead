package httpapi

import (
	"context"
	"net/http"

	"openread/internal/auth"
)

const sessionCookieName = "session"

type contextKey int

const userContextKey contextKey = 0

// authMiddleware resolves the session cookie to a user (or none) and injects it
// into the request context. Authentication failures are treated as "no user";
// each handler decides whether that is a 401.
func (s *server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var u auth.User
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			if user, err := auth.Authenticate(s.db, c.Value); err == nil {
				u = user
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey, u)))
	})
}

// currentUser returns the authenticated user, if any. User ids are always
// positive, so a zero id means unauthenticated.
func currentUser(r *http.Request) (auth.User, bool) {
	u, _ := r.Context().Value(userContextKey).(auth.User)
	return u, u.ID != 0
}

// requireUser returns the authenticated user, writing 401 when absent.
func requireUser(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	u, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return auth.User{}, false
	}
	return u, true
}

// requireAdmin returns the authenticated user after checking the admin role,
// writing 401 when unauthenticated and 403 when the user is not an admin.
func requireAdmin(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	u, ok := requireUser(w, r)
	if !ok {
		return auth.User{}, false
	}
	if u.Role != "admin" {
		writeError(w, http.StatusForbidden, "forbidden")
		return auth.User{}, false
	}
	return u, true
}

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}
