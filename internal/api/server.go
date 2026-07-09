package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"portus/internal/apnet"
	"portus/internal/auth"
	"portus/internal/config"
	"portus/internal/jobs"
	"portus/internal/sshkey"
	"portus/internal/storage"
	"portus/internal/system"
	"portus/internal/tailscale"
	"portus/internal/updates"
	"portus/internal/wifi"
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
	jobs      *jobs.Manager
	storage   *storage.Service
	sshKeys   *sshkey.Manager
	updates   *updates.Service

	sessions     *auth.SessionManager
	secureCookie bool // set the Secure flag on the session cookie (HTTPS only)
}

// New constructs the server and wires up all routes. The dependencies are
// injected: production passes real implementations, dev/tests pass fakes.
func New(log *slog.Logger, store *config.Store, wifiBackend wifi.Backend, ap *apnet.Manager, sys *system.Service, ts tailscale.Backend, jobMgr *jobs.Manager, storageSvc *storage.Service, sshKeys *sshkey.Manager, updSvc *updates.Service) *Server {
	s := &Server{
		log:       log,
		router:    chi.NewRouter(),
		cfg:       store,
		wifi:      wifiBackend,
		ap:        ap,
		system:    sys,
		tailscale: ts,
		jobs:      jobMgr,
		storage:   storageSvc,
		sshKeys:   sshKeys,
		updates:   updSvc,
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
