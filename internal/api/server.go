package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"portable-router/internal/apnet"
	"portable-router/internal/auth"
	"portable-router/internal/config"
	"portable-router/internal/system"
	"portable-router/internal/tailscale"
	"portable-router/internal/wifi"
)

// sessionTTL is how long a login stays valid.
const sessionTTL = 24 * time.Hour

// Server holds the shared dependencies of the HTTP service. Handlers are
// methods on *Server, so they reach these without package-level globals.
type Server struct {
	log       *slog.Logger
	router    chi.Router
	cfg       *config.Store
	wifi      wifi.Backend
	ap        *apnet.Manager
	system    *system.Service
	tailscale tailscale.Backend

	sessions     *auth.SessionManager
	secureCookie bool // set the Secure flag on the session cookie (HTTPS only)
}

// New constructs the server and wires up all routes. The dependencies are
// injected: production passes real implementations, dev/tests pass fakes.
func New(log *slog.Logger, store *config.Store, wifiBackend wifi.Backend, ap *apnet.Manager, sys *system.Service, ts tailscale.Backend) *Server {
	s := &Server{
		log:       log,
		router:    chi.NewRouter(),
		cfg:       store,
		wifi:      wifiBackend,
		ap:        ap,
		system:    sys,
		tailscale: ts,
		sessions:  auth.NewSessionManager(sessionTTL),
		// LAN-only HTTP for now; flip on when served over HTTPS.
		secureCookie: false,
	}
	s.routes() // register everything once, at construction time
	return s
}

// ServeHTTP makes *Server itself an http.Handler by delegating to the router.
// This lets us hand the Server straight to http.Server without exposing the
// router type outside the package.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}
