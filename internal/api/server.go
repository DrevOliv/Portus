package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"portable-router/internal/config"
	"portable-router/internal/sysops"
	"portable-router/internal/wifi"
)

// Server holds the shared dependencies of the HTTP service. Handlers are
// methods on *Server, so they reach these without package-level globals.
type Server struct {
	log    *slog.Logger
	router chi.Router
	cfg    *config.Store
	wifi   *wifi.Service
}

// New constructs the server and wires up all routes. The runner and config
// store are injected so production passes sysops.Exec{} + the on-disk store
// while tests pass a *sysops.FakeRunner + a temp store.
func New(log *slog.Logger, run sysops.Runner, store *config.Store) *Server {
	s := &Server{
		log:    log,
		router: chi.NewRouter(),
		cfg:    store,
		wifi:   wifi.New(run, log),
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
