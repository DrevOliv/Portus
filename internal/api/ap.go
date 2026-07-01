package api

import (
	"context"
	"net/http"
	"time"

	"portable-router/internal/config"
)

// rolesRequest changes which interfaces fill the AP and upstream roles.
type rolesRequest struct {
	ApIface       string `json:"ap_iface"`
	UpstreamIface string `json:"upstream_iface"`
}

// handleWifiSetRoles reassigns the interface roles and re-applies the AP:
// POST /api/wifi/roles. If the AP interface changes, the old one is handed back
// to NetworkManager.
func (s *Server) handleWifiSetRoles() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req rolesRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.ApIface == "" {
			respondError(w, http.StatusBadRequest, "ap_iface is required")
			return
		}
		// One radio can't be both the AP and the upstream client at once.
		if req.UpstreamIface != "" && req.UpstreamIface == req.ApIface {
			respondError(w, http.StatusBadRequest, "ap_iface and upstream_iface must be different interfaces")
			return
		}

		old := s.cfg.Get().Wifi
		newCfg, err := s.cfg.Update(func(c *config.Config) {
			c.Wifi.ApIface = req.ApIface
			c.Wifi.UpstreamIface = req.UpstreamIface
		})
		if err != nil {
			respondError(w, http.StatusInternalServerError, "saving configuration failed")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		// If the AP moved to a different interface, release the old one: flush its
		// AP static IP and hand it back to NetworkManager so it can be reused.
		if old.ApIface != "" && old.ApIface != req.ApIface {
			if err := s.ap.ReleaseAP(ctx, old.ApIface); err != nil {
				s.log.Warn("releasing old AP interface failed", "iface", old.ApIface, "err", err)
			}
		}

		if err := s.ap.ApplyAP(ctx, newCfg.Wifi); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{
			"ap_iface":       req.ApIface,
			"upstream_iface": req.UpstreamIface,
		})
	}
}

// handleAPStart re-applies the access point from the current config:
// POST /api/wifi/ap/start. Useful after changing AP settings.
func (s *Server) handleAPStart() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		if err := s.ap.ApplyAP(ctx, s.cfg.Get().Wifi); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "ap started"})
	}
}

// handleAPStop takes the access point down: POST /api/wifi/ap/stop.
func (s *Server) handleAPStop() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		if err := s.ap.StopAP(ctx); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "ap stopped"})
	}
}
