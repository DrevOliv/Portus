package api

import (
	"context"
	"net/http"
	"time"

	"portable-router/internal/wifi"
)

// handleWifiInterfaces lists the wireless interfaces and their AP capability:
// GET /api/wifi/interfaces. Feeds the setup wizard's role dropdowns.
func (s *Server) handleWifiInterfaces() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		ifaces, err := s.wifi.Interfaces(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, ifaces)
	}
}

// upstreamIface returns the configured upstream (wifi client) interface, or ""
// if upstream is ethernet / not yet configured.
func (s *Server) upstreamIface() string {
	return s.cfg.Get().Wifi.UpstreamIface
}

// handleWifiScan lists nearby networks on the configured upstream interface:
// GET /api/wifi/scan
func (s *Server) handleWifiScan() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		iface := s.upstreamIface()
		if iface == "" {
			respondError(w, http.StatusBadRequest, "no upstream wifi interface configured")
			return
		}

		// A scan can take a few seconds; bound it so a stuck nmcli can't hang.
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		networks, err := s.wifi.Scan(ctx, iface)
		if err != nil {
			// 502: we reached the daemon fine, but the underlying system op failed.
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}

		// Hide our own hotspot: the AP the Pi broadcasts shows up in the scan, but
		// you can't join yourself, so drop it from the upstream list.
		respondJSON(w, http.StatusOK, withoutSSID(networks, s.cfg.Get().Wifi.ApSSID))
	}
}

// withoutSSID returns networks with any entry matching ssid removed. Returns a
// non-nil (possibly empty) slice so the response is always a JSON array.
func withoutSSID(networks []wifi.Network, ssid string) []wifi.Network {
	out := make([]wifi.Network, 0, len(networks))
	for _, n := range networks {
		if ssid != "" && n.SSID == ssid {
			continue
		}
		out = append(out, n)
	}
	return out
}

// connectRequest is the JSON body for POST /api/wifi/connect. The interface is
// not part of the request — it always uses the configured upstream interface.
type connectRequest struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`
}

// handleWifiConnect joins a network: POST /api/wifi/connect
func (s *Server) handleWifiConnect() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req connectRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.SSID == "" {
			respondError(w, http.StatusBadRequest, "ssid is required")
			return
		}
		iface := s.upstreamIface()
		if iface == "" {
			respondError(w, http.StatusBadRequest, "no upstream wifi interface configured")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()

		if err := s.wifi.Connect(ctx, req.SSID, req.Password, iface); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{
			"ssid":   req.SSID,
			"status": "connected",
		})
	}
}

// handleWifiDisconnect drops the upstream Wi-Fi connection: POST /api/wifi/disconnect.
// NetworkManager won't auto-reconnect afterwards until a network is joined again.
func (s *Server) handleWifiDisconnect() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		iface := s.upstreamIface()
		if iface == "" {
			respondError(w, http.StatusBadRequest, "no upstream wifi interface configured")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		if err := s.wifi.Disconnect(ctx, iface); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "disconnected"})
	}
}
