package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"portus/internal/wifi"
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
		// The configured upstream iface owns scans after setup. During the setup
		// wizard there's no config yet, so allow an explicit ?iface= override
		// (the wizard passes the interface it's assigning the upstream role).
		iface := s.upstreamIface()
		if q := r.URL.Query().Get("iface"); q != "" {
			iface = q
		}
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
// For an enterprise (802.1X) network, identity is set and password is the
// account password; for a personal network only password matters.
type connectRequest struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`

	// Iface overrides which interface joins the network. Empty means "use the
	// configured upstream" (the normal post-setup case); the setup wizard sets
	// it because no upstream is configured yet.
	Iface string `json:"iface"`

	// Enterprise (WPA-Enterprise / 802.1X) fields — ignored unless identity is set.
	Identity          string `json:"identity"`
	AnonymousIdentity string `json:"anonymous_identity"`
	EAP               string `json:"eap"`    // "peap" (default) | "ttls"
	Phase2            string `json:"phase2"` // "mschapv2" (default)
}

// handleWifiConnections: GET /api/wifi/connections — the remembered Wi-Fi
// profiles NetworkManager can auto-join.
func (s *Server) handleWifiConnections() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		conns, err := s.wifi.SavedConnections(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		if conns == nil {
			conns = []wifi.SavedConnection{} // always a JSON array
		}
		respondJSON(w, http.StatusOK, conns)
	}
}

// handleWifiForget: DELETE /api/wifi/connections/{uuid} — forget a saved network.
func (s *Server) handleWifiForget() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uuid := chi.URLParam(r, "uuid")
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		if err := s.wifi.ForgetConnection(ctx, uuid); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "forgotten"})
	}
}

// handleWifiSetAutoconnect: POST /api/wifi/connections/{uuid}/autoconnect —
// enable/disable whether a saved network auto-joins when in range.
func (s *Server) handleWifiSetAutoconnect() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		uuid := chi.URLParam(r, "uuid")
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		if err := s.wifi.SetAutoconnect(ctx, uuid, req.Enabled); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]bool{"autoconnect": req.Enabled})
	}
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
		if req.Iface != "" {
			iface = req.Iface
		}
		if iface == "" {
			respondError(w, http.StatusBadRequest, "no upstream wifi interface configured")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()

		if err := s.wifi.Connect(ctx, wifi.ConnectParams{
			SSID:              req.SSID,
			Iface:             iface,
			Password:          req.Password,
			Identity:          req.Identity,
			AnonymousIdentity: req.AnonymousIdentity,
			EAP:               req.EAP,
			Phase2:            req.Phase2,
		}); err != nil {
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
