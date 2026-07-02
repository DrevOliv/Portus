package api

import (
	"context"
	"net/http"
	"time"

	"portable-router/internal/wifi"
)

// apStatusView is the non-secret view of the access-point config (never the
// passphrase), plus whether the AP is actually live right now.
type apStatusView struct {
	SSID    string `json:"ssid"`
	Iface   string `json:"iface"`
	Country string `json:"country"`
	Running bool   `json:"running"` // hostapd is active
}

// upstreamStatusView describes how the router reaches the internet.
type upstreamStatusView struct {
	Mode  string `json:"mode"`  // "wifi" or "ethernet"
	Iface string `json:"iface"` // wifi interface name, "" when ethernet
}

// statusResponse is the authenticated dashboard snapshot: the current config
// plus the detected interfaces, so the SPA can render the overview and the
// role/hotspot controls without a read-config-then-guess dance.
type statusResponse struct {
	SetupComplete bool               `json:"setup_complete"`
	AP            apStatusView       `json:"ap"`
	Upstream      upstreamStatusView `json:"upstream"`
	Interfaces    []wifi.Interface   `json:"interfaces"`
}

// handleStatus: GET /api/status — a safe summary of the live configuration.
func (s *Server) handleStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := s.cfg.Get()

		mode := "ethernet"
		if cfg.Wifi.UpstreamIface != "" {
			mode = "wifi"
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		resp := statusResponse{
			SetupComplete: cfg.SetupComplete,
			AP: apStatusView{
				SSID:    cfg.Wifi.ApSSID,
				Iface:   cfg.Wifi.ApIface,
				Country: cfg.Wifi.Country,
				Running: s.ap.Running(ctx),
			},
			Upstream: upstreamStatusView{Mode: mode, Iface: cfg.Wifi.UpstreamIface},
		}

		// Interface detection is best-effort; a failure shouldn't fail the call.
		if ifaces, err := s.wifi.Interfaces(ctx); err != nil {
			s.log.Warn("interface detection failed during status", "err", err)
		} else {
			resp.Interfaces = ifaces
		}

		respondJSON(w, http.StatusOK, resp)
	}
}
