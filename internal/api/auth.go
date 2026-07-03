package api

import (
	"context"
	"net/http"
	"time"

	"portus/internal/auth"
	"portus/internal/config"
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

// changePasswordRequest is the body of POST /api/auth/password.
type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// handleChangePassword changes the admin password. It's behind the auth gate,
// but still re-checks the current password so a hijacked session can't silently
// lock the owner out. The system login password is kept in sync (non-fatal).
func (s *Server) handleChangePassword() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req changePasswordRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		if ok, err := auth.Verify(req.CurrentPassword, s.cfg.Get().Auth.PasswordHash); err != nil || !ok {
			respondError(w, http.StatusUnauthorized, "current password is incorrect")
			return
		}
		if len(req.NewPassword) < 8 {
			respondError(w, http.StatusBadRequest, "new password must be at least 8 characters")
			return
		}

		hash, err := auth.Hash(req.NewPassword)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "hashing password failed")
			return
		}
		if _, err := s.cfg.Update(func(c *config.Config) { c.Auth.PasswordHash = hash }); err != nil {
			respondError(w, http.StatusInternalServerError, "saving configuration failed")
			return
		}

		// Keep the system (SSH) admin password in step with the web password.
		pwCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		if err := s.system.SetLoginPassword(pwCtx, req.NewPassword); err != nil {
			s.log.Error("setting system admin password failed", "err", err)
		}
		cancel()

		respondJSON(w, http.StatusOK, map[string]bool{"changed": true})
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
