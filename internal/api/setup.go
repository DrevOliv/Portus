package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"portus/internal/auth"
	"portus/internal/config"
	"portus/internal/wifi"
)

// gate guards the API in two phases:
//   - Before setup: only the setup + detection endpoints are reachable (403
//     otherwise), open on the local network so the wizard is usable.
//   - After setup: everything requires a valid login session (401 otherwise),
//     except a few public endpoints (health, login, session, logout).
func (s *Server) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		if !s.cfg.Get().SetupComplete {
			if allowedDuringSetup(path) {
				next.ServeHTTP(w, r)
				return
			}
			respondError(w, http.StatusForbidden, "device not set up yet; complete /api/setup first")
			return
		}

		if isPublicPath(path) || s.authed(r) {
			next.ServeHTTP(w, r)
			return
		}
		respondError(w, http.StatusUnauthorized, "authentication required")
	})
}

// allowedDuringSetup is the whitelist of paths reachable before setup completes.
func allowedDuringSetup(path string) bool {
	switch {
	case path == "/api/health":
		return true
	case path == "/api/auth/session": // SPA's bootstrap probe (setup + auth state)
		return true
	case path == "/api/wifi/interfaces": // wizard needs the interface list
		return true
	case path == "/api/wifi/scan": // wizard's Internet step lists nearby networks
		return true
	case path == "/api/wifi/connect": // ...and can join one as the uplink
		return true
	case strings.HasPrefix(path, "/api/setup"):
		return true
	default:
		return false
	}
}

// isPublicPath lists endpoints reachable without a session after setup, so the
// SPA can check auth state and log in.
func isPublicPath(path string) bool {
	switch path {
	case "/api/health", "/api/auth/login", "/api/auth/logout", "/api/auth/session":
		return true
	default:
		return false
	}
}

// setupStatusResponse tells the SPA whether to show the wizard, and gives it the
// detected interfaces plus the recommended default role assignment to pre-fill.
type setupStatusResponse struct {
	SetupComplete bool             `json:"setup_complete"`
	Interfaces    []wifi.Interface `json:"interfaces"`
	Defaults      setupDefaults    `json:"defaults"`
}

type setupDefaults struct {
	ApIface       string `json:"ap_iface"`
	UpstreamIface string `json:"upstream_iface"`
	// Country is the best-effort regulatory country to pre-fill the wizard's
	// Advanced section, "" if unknown. Today it echoes any country already in
	// config; neighbour-based detection lands with the first-boot temporary
	// hotspot bring-up. The region the user picks is the real source of truth.
	Country string `json:"country"`
}

// handleSetupStatus: GET /api/setup/status
func (s *Server) handleSetupStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		resp := setupStatusResponse{SetupComplete: s.cfg.Get().SetupComplete}
		// Pre-fill the country from whatever's already in config (e.g. the temp
		// hotspot's detected regulatory domain on first boot); "" otherwise.
		country := s.cfg.Get().Wifi.Country

		// Interface detection can fail (e.g. no iw); that shouldn't break the
		// status call, so log and return an empty list.
		if ifaces, err := s.wifi.Interfaces(ctx); err != nil {
			s.log.Warn("interface detection failed during setup status", "err", err)
		} else {
			ap, upstream := wifi.PickRoles(ifaces)
			resp.Interfaces = ifaces
			resp.Defaults = setupDefaults{ApIface: ap, UpstreamIface: upstream, Country: country}
		}

		respondJSON(w, http.StatusOK, resp)
	}
}

// setupRequest is the body of POST /api/setup — everything the wizard collects.
type setupRequest struct {
	AdminPassword string `json:"admin_password"`
	ApSSID        string `json:"ap_ssid"`
	ApPassword    string `json:"ap_password"`
	ApIface       string `json:"ap_iface"`
	UpstreamIface string `json:"upstream_iface"` // "" = ethernet upstream
	Country       string `json:"country"`

	// Optional: join an upstream wifi network as part of setup.
	UpstreamSSID     string `json:"upstream_ssid"`
	UpstreamPassword string `json:"upstream_password"`
}

// handleSetupSubmit: POST /api/setup — validate, persist, mark complete.
func (s *Server) handleSetupSubmit() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Refuse to re-run setup once done: after that it's an authenticated op.
		if s.cfg.Get().SetupComplete {
			respondError(w, http.StatusConflict, "device is already set up")
			return
		}

		var req setupRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		if msg := validateSetup(req); msg != "" {
			respondError(w, http.StatusBadRequest, msg)
			return
		}

		hash, err := auth.Hash(req.AdminPassword)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "hashing password failed")
			return
		}

		newCfg, err := s.cfg.Update(func(c *config.Config) {
			c.Auth.PasswordHash = hash
			c.Wifi.ApSSID = req.ApSSID
			c.Wifi.ApPassword = req.ApPassword
			c.Wifi.ApIface = req.ApIface
			c.Wifi.UpstreamIface = req.UpstreamIface
			c.Wifi.Country = strings.ToUpper(req.Country)
			c.SetupComplete = true
		})
		if err != nil {
			respondError(w, http.StatusInternalServerError, "saving configuration failed")
			return
		}

		// Set the system admin password to match the web password (we have the
		// plaintext here; only the hash is stored). Non-fatal.
		pwCtx, pwCancel := context.WithTimeout(r.Context(), 15*time.Second)
		if err := s.system.SetLoginPassword(pwCtx, req.AdminPassword); err != nil {
			s.log.Error("setting system admin password failed", "err", err)
		}
		pwCancel()

		// Bring the access point up from the saved config.
		applyCtx, applyCancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer applyCancel()
		if err := s.ap.ApplyAP(applyCtx, newCfg.Wifi, newCfg.Adblock.Enabled); err != nil {
			// Config is saved; report the AP problem but don't undo setup.
			s.log.Error("bringing up AP during setup failed", "err", err)
		}

		// Optionally connect upstream now, if the wizard supplied credentials.
		if req.UpstreamSSID != "" && req.UpstreamIface != "" {
			ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
			defer cancel()
			if err := s.wifi.Connect(ctx, wifi.ConnectParams{SSID: req.UpstreamSSID, Iface: req.UpstreamIface, Password: req.UpstreamPassword}); err != nil {
				// Setup still succeeded; report the upstream issue non-fatally.
				s.log.Warn("upstream connect during setup failed", "err", err)
			}
		}

		s.log.Info("setup complete", "ap_iface", req.ApIface, "upstream_iface", req.UpstreamIface)
		respondJSON(w, http.StatusOK, map[string]bool{"setup_complete": true})
	}
}

// validateSetup returns a human-readable error message, or "" if the request is
// valid. Kept separate so it's easy to unit-test.
func validateSetup(req setupRequest) string {
	switch {
	case len(req.AdminPassword) < 8:
		return "admin_password must be at least 8 characters"
	case req.ApSSID == "":
		return "ap_ssid is required"
	case len(req.ApPassword) < 8:
		return "ap_password must be at least 8 characters (WPA2 minimum)"
	case req.ApIface == "":
		return "ap_iface is required"
	case len(req.Country) != 2:
		return "country must be a 2-letter code (e.g. US)"
	default:
		return ""
	}
}
