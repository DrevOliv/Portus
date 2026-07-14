package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// routes registers every route. Keep this as the single, scannable map of the
// whole API surface — as the project grows, new domains get added here.
func (s *Server) routes() {
	s.router.Use(middleware.Logger)    // log every request
	s.router.Use(middleware.Recoverer) // turn a handler panic into a 500 instead of a crash

	s.router.Route("/api", func(r chi.Router) {
		// Gate the whole API: before setup only the wizard is reachable; after
		// setup everything needs a login session (bar a few public endpoints).
		r.Use(s.gate)

		r.Get("/health", s.handleHealth())
		r.Get("/status", s.handleStatus()) // legacy aggregate snapshot (until the SPA migrates to the per-service endpoints below)

		// Per-service status: each subsystem reports independently so a slow or
		// failing one can't blank out the others; the SPA fans these out in parallel.
		r.Get("/network/status", s.handleNetworkStatus()) // active uplink (ethernet vs wifi)
		r.Get("/devices", s.handleDevices())              // clients connected to the AP

		r.Route("/hotspot", func(r chi.Router) {
			r.Get("/status", s.handleHotspotStatus())
		})

		r.Route("/system", func(r chi.Router) {
			r.Post("/shutdown", s.handleShutdown())
			r.Post("/reboot", s.handleReboot())
		})

		// Updates: cached availability (for the badge/banner), plus the app
		// self-updater and the system (apt) package updater.
		r.Route("/updates", func(r chi.Router) {
			r.Get("/", s.handleUpdatesAvailability())

			r.Get("/app", s.handleAppUpdateCheck()) // live check
			r.Post("/app", s.handleAppUpdate())     // download+install+restart
			r.Get("/app/status", s.handleAppUpdateStatus())

			r.Post("/system/check", s.handleSystemUpdateCheck()) // live apt check
			r.Post("/system", s.handleSystemUpdate())            // apt upgrade
			r.Get("/system/status", s.handleSystemUpdateStatus())
		})

		r.Route("/auth", func(r chi.Router) {
			r.Post("/login", s.handleLogin())
			r.Post("/logout", s.handleLogout())
			r.Get("/session", s.handleSession())
			r.Post("/password", s.handleChangePassword()) // change admin password (authed)
		})

		r.Route("/setup", func(r chi.Router) {
			r.Get("/status", s.handleSetupStatus())
			r.Post("/", s.handleSetupSubmit())
		})

		r.Route("/wifi", func(r chi.Router) {
			r.Get("/interfaces", s.handleWifiInterfaces())
			r.Get("/status", s.handleWifiStatus()) // upstream wifi client link
			r.Post("/roles", s.handleWifiSetRoles())
			r.Get("/scan", s.handleWifiScan())
			r.Post("/connect", s.handleWifiConnect())
			r.Post("/disconnect", s.handleWifiDisconnect())

			r.Get("/connections", s.handleWifiConnections())                        // remembered profiles
			r.Delete("/connections/{uuid}", s.handleWifiForget())                   // forget one
			r.Post("/connections/{uuid}/autoconnect", s.handleWifiSetAutoconnect()) // toggle auto-join

			r.Route("/ap", func(r chi.Router) {
				r.Get("/config", s.handleAPConfig())       // AP name/password/country
				r.Put("/config", s.handleSetAPConfig())    // change + re-apply
				r.Get("/adblock", s.handleAdblockConfig()) // DNS adblocking state
				r.Put("/adblock", s.handleSetAdblock())    // toggle DNS adblocking
				r.Post("/start", s.handleAPStart())
				r.Post("/stop", s.handleAPStop())
			})
		})

		r.Route("/tailscale", func(r chi.Router) {
			r.Get("/status", s.handleTailscaleStatus())
			r.Post("/login", s.handleTailscaleLogin())
			r.Post("/logout", s.handleTailscaleLogout())
			r.Post("/up", s.handleTailscaleRunning(true))
			r.Post("/down", s.handleTailscaleRunning(false))
			r.Post("/exit-node", s.handleTailscaleExitNode())
			r.Post("/accept-routes", s.handleTailscaleAcceptRoutes())
		})

		// Backup (rsync) jobs and their global settings. Settings persist in the
		// config; jobs are ephemeral, run-once, and polled for live progress.
		r.Route("/sync", func(r chi.Router) {
			r.Get("/settings", s.handleSyncSettings())
			r.Put("/settings", s.handleSyncSetSettings())

			r.Get("/jobs", s.handleSyncListJobs())
			r.Post("/jobs", s.handleSyncCreateJob())
			r.Route("/jobs/{id}", func(r chi.Router) {
				r.Get("/", s.handleSyncGetJob())
				r.Delete("/", s.handleSyncRemoveJob())
				r.Post("/cancel", s.handleSyncCancelJob())
				r.Post("/retry", s.handleSyncRetryJob())
			})

			// Storage: attached drives (list/mount/unmount) and folder browsing
			// on both sides (local source, remote destination).
			r.Get("/key", s.handleServerKey())    // daemon public SSH key to authorize on the server
			r.Post("/test", s.handleTestServer()) // check the destination server is reachable
			r.Get("/drives", s.handleDrives())
			r.Post("/drives/mount", s.handleMountDrive())
			r.Post("/drives/unmount", s.handleUnmountDrive())
			r.Get("/browse", s.handleBrowse())
			r.Get("/browse/remote", s.handleBrowseRemote())
			r.Post("/browse/remote/mkdir", s.handleRemoteMkdir())
		})
	})

	// Everything not under /api is the single-page app (served from the embedded
	// build, with an index.html fallback for client-side routes).
	s.router.Handle("/*", s.spaHandler())
}

// handleHealth reports that the daemon is up. Returning the http.HandlerFunc
// from a method lets us do per-handler setup once in the future (none yet).
func (s *Server) handleHealth() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
