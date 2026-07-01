package api

import (
	"context"
	"net/http"
	"time"
)

// handleTailscaleStatus: GET /api/tailscale/status
func (s *Server) handleTailscaleStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		st, err := s.tailscale.Status(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, st)
	}
}

// handleTailscaleLogin: POST /api/tailscale/login. Starts interactive login and
// returns an auth URL for the user to open, or an empty one if already logged in.
func (s *Server) handleTailscaleLogin() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		authURL, err := s.tailscale.Login(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"auth_url": authURL})
	}
}

// handleTailscaleLogout: POST /api/tailscale/logout
func (s *Server) handleTailscaleLogout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		if err := s.tailscale.Logout(ctx); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "logged out"})
	}
}

// handleTailscaleUp / Down: POST /api/tailscale/up | /down
func (s *Server) handleTailscaleRunning(up bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		if err := s.tailscale.SetRunning(ctx, up); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]bool{"running": up})
	}
}

// exitNodeRequest is the body of POST /api/tailscale/exit-node. An empty ip
// clears the exit node.
type exitNodeRequest struct {
	IP string `json:"ip"`
}

// handleTailscaleExitNode: POST /api/tailscale/exit-node
func (s *Server) handleTailscaleExitNode() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req exitNodeRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		if err := s.tailscale.SetExitNode(ctx, req.IP); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"exit_node": req.IP})
	}
}

// acceptRoutesRequest is the body of POST /api/tailscale/accept-routes.
type acceptRoutesRequest struct {
	Enabled bool `json:"enabled"`
}

// handleTailscaleAcceptRoutes: POST /api/tailscale/accept-routes
func (s *Server) handleTailscaleAcceptRoutes() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req acceptRoutesRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		if err := s.tailscale.SetAcceptRoutes(ctx, req.Enabled); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]bool{"accept_routes": req.Enabled})
	}
}
