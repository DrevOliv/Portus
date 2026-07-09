package api

import (
	"context"
	"net/http"
	"time"
)

// handleUpdatesAvailability: GET /api/updates — the cached "is anything to
// update?" snapshot (cheap; the background checker keeps it fresh). The UI polls
// this to render the settings badge and the homepage banner.
func (s *Server) handleUpdatesAvailability() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, s.updates.Availability())
	}
}

// handleAppUpdateCheck: GET /api/updates/app — is a newer app release available?
func (s *Server) handleAppUpdateCheck() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		info, err := s.updates.AppCheck(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, info)
	}
}

// handleAppUpdate: POST /api/updates/app — download, verify, install the latest
// app binary and restart onto it. Returns immediately; the daemon restarts a
// moment later, so the client should expect the connection to drop and reconnect.
func (s *Server) handleAppUpdate() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.updates.StartAppUpdate(); err != nil {
			respondError(w, http.StatusConflict, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "updating"})
	}
}

// handleAppUpdateStatus: GET /api/updates/app/status — progress of the app update.
func (s *Server) handleAppUpdateStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, s.updates.AppStatus())
	}
}

// handleSystemUpdateCheck: POST /api/updates/system/check — refresh apt lists and
// report the upgradable packages. POST because it side-effects (writes apt lists).
func (s *Server) handleSystemUpdateCheck() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()

		pkgs, err := s.updates.SystemCheck(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		if pkgs == nil {
			pkgs = []string{}
		}
		respondJSON(w, http.StatusOK, map[string]any{"packages": pkgs, "count": len(pkgs)})
	}
}

// systemUpdateRequest is the body of POST /api/updates/system.
type systemUpdateRequest struct {
	Full bool `json:"full"` // full-upgrade (may add/remove packages) vs plain upgrade
}

// handleSystemUpdate: POST /api/updates/system — start an apt upgrade in the
// background. It may restart networking, so the caller should warn the user.
func (s *Server) handleSystemUpdate() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req systemUpdateRequest
		_ = decodeJSON(r, &req) // body is optional; default full=false

		if err := s.updates.StartSystemUpgrade(req.Full); err != nil {
			respondError(w, http.StatusConflict, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "updating"})
	}
}

// handleSystemUpdateStatus: GET /api/updates/system/status — progress of the
// system update.
func (s *Server) handleSystemUpdateStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, s.updates.SystemStatus())
	}
}

// handleReboot: POST /api/system/reboot — restart the device (used after a system
// update that needs a reboot to finish).
func (s *Server) handleReboot() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		if err := s.system.Reboot(ctx); err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "rebooting"})
	}
}
