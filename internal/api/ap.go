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

// hotspotStatusResponse is the live access-point view: config plus whether it's
// actually broadcasting and how many clients are connected.
type hotspotStatusResponse struct {
	Running bool   `json:"running"`
	SSID    string `json:"ssid"`
	Iface   string `json:"iface"`
	Country string `json:"country"`
	Clients int    `json:"clients"`
}

// handleHotspotStatus: GET /api/hotspot/status
func (s *Server) handleHotspotStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		cfg := s.cfg.Get().Wifi
		resp := hotspotStatusResponse{
			Running: s.ap.Running(ctx),
			SSID:    cfg.ApSSID,
			Iface:   cfg.ApIface,
			Country: cfg.Country,
		}
		// Client count from hostapd's associated stations (live); best-effort, so
		// a query error doesn't fail the whole status call.
		if stations, err := s.ap.Stations(ctx, cfg.ApIface); err != nil {
			s.log.Warn("reading AP stations failed", "err", err)
		} else {
			resp.Clients = len(stations)
		}
		respondJSON(w, http.StatusOK, resp)
	}
}

// handleDevices: GET /api/devices — the devices currently connected to the AP,
// from dnsmasq's DHCP leases.
func (s *Server) handleDevices() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		devices, err := s.ap.ConnectedDevices(ctx, s.cfg.Get().Wifi.ApIface)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, devices)
	}
}
