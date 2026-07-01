package api

import (
	"net/http"
	"time"

	"portable-router/internal/auth"
)

// sessionCookie is the cookie holding the login session token.
const sessionCookie = "pr_session"

// loginRequest is the body of POST /api/auth/login.
type loginRequest struct {
	Password string `json:"password"`
}

// handleLogin verifies the password against the stored hash and, on success,
// sets a session cookie.
func (s *Server) handleLogin() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req loginRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}

		ok, err := auth.Verify(req.Password, s.cfg.Get().Auth.PasswordHash)
		if err != nil || !ok {
			respondError(w, http.StatusUnauthorized, "invalid password")
			return
		}

		token, err := s.sessions.Create()
		if err != nil {
			respondError(w, http.StatusInternalServerError, "creating session failed")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookie,
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			Secure:   s.secureCookie,
			MaxAge:   int(24 * time.Hour / time.Second),
		})
		respondJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
	}
}

// handleLogout clears the session.
func (s *Server) handleLogout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil {
			s.sessions.Delete(c.Value)
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookie,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			MaxAge:   -1, // delete
		})
		respondJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
	}
}

// sessionResponse is the SPA's bootstrap probe. It's a public endpoint, so it
// carries both bits the app needs to pick its top-level phase without any other
// call: whether setup is done, and whether the caller is logged in. (The
// detailed setup wizard data still comes from /api/setup/status, which is only
// reachable — and only needed — before setup completes.)
type sessionResponse struct {
	Authenticated bool `json:"authenticated"`
	SetupComplete bool `json:"setup_complete"`
}

// handleSession reports setup + auth state — the SPA uses this to decide between
// the setup wizard, the login screen, and the app.
func (s *Server) handleSession() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, sessionResponse{
			Authenticated: s.authed(r),
			SetupComplete: s.cfg.Get().SetupComplete,
		})
	}
}

// authed reports whether the request carries a valid session cookie.
func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	return s.sessions.Valid(c.Value)
}
