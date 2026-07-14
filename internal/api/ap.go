package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"portus/internal/config"
)

// apConfig is the editable access-point settings: the broadcast name, its WPA2
// passphrase, and the regulatory country. Exposed (passphrase included) to the
// authenticated admin so the Settings page can show and change them.
type apConfig struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`
	Country  string `json:"country"`
}

// handleAPConfig: GET /api/wifi/ap/config — the current access-point settings.
func (s *Server) handleAPConfig() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := s.cfg.Get().Wifi
		respondJSON(w, http.StatusOK, apConfig{
			SSID:     cfg.ApSSID,
			Password: cfg.ApPassword,
			Country:  cfg.Country,
		})
	}
}

// handleSetAPConfig: PUT /api/wifi/ap/config — change the access-point name,
// password, and country, then re-apply so the hotspot reflects them immediately.
func (s *Server) handleSetAPConfig() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req apConfig
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		switch {
		case req.SSID == "":
			respondError(w, http.StatusBadRequest, "ssid is required")
			return
		case len(req.Password) < 8:
			respondError(w, http.StatusBadRequest, "password must be at least 8 characters (WPA2 minimum)")
			return
		case len(req.Country) != 2:
			respondError(w, http.StatusBadRequest, "country must be a 2-letter code (e.g. US)")
			return
		}

		newCfg, err := s.cfg.Update(func(c *config.Config) {
			c.Wifi.ApSSID = req.SSID
			c.Wifi.ApPassword = req.Password
			c.Wifi.Country = strings.ToUpper(req.Country)
		})
		if err != nil {
			respondError(w, http.StatusInternalServerError, "saving configuration failed")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := s.ap.ApplyAP(ctx, newCfg.Wifi, newCfg.Adblock.Enabled); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, apConfig{
			SSID:     newCfg.Wifi.ApSSID,
			Password: newCfg.Wifi.ApPassword,
			Country:  newCfg.Wifi.Country,
		})
	}
}

// adblockConfig is the DNS adblocking state exposed to the admin: a simple
// on/off. The blocklist itself (which list, how many domains) is an internal
// detail the UI doesn't need to configure.
type adblockConfig struct {
	Enabled bool `json:"enabled"`
}

// handleAdblockConfig: GET /api/wifi/ap/adblock — whether DNS adblocking is on.
func (s *Server) handleAdblockConfig() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, adblockConfig{Enabled: s.cfg.Get().Adblock.Enabled})
	}
}

// handleSetAdblock: PUT /api/wifi/ap/adblock — turn DNS adblocking on or off.
//
// Applies before persisting (the reverse of the other AP handlers): enabling
// downloads a multi-MB list and restarts dnsmasq, which can genuinely fail, so
// we only record the new state once dnsmasq is actually serving it. That keeps
// the toggle honest — a failed download leaves the setting off rather than
// showing "on" with nothing being blocked.
func (s *Server) handleSetAdblock() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req adblockConfig
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}

		// Generous timeout: the first enable downloads the blocklist, which can be
		// slow on a constrained uplink.
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()

		if err := s.ap.SetAdblock(ctx, s.cfg.Get().Wifi.ApIface, req.Enabled); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		if _, err := s.cfg.Update(func(c *config.Config) { c.Adblock.Enabled = req.Enabled }); err != nil {
			respondError(w, http.StatusInternalServerError, "saving configuration failed")
			return
		}
		respondJSON(w, http.StatusOK, adblockConfig{Enabled: req.Enabled})
	}
}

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

		if err := s.ap.ApplyAP(ctx, newCfg.Wifi, newCfg.Adblock.Enabled); err != nil {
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

		cfg := s.cfg.Get()
		if err := s.ap.ApplyAP(ctx, cfg.Wifi, cfg.Adblock.Enabled); err != nil {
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
