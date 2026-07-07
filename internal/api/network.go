package api

import (
	"context"
	"net"
	"net/http"
	"time"

	"portus/internal/wifi"
)

// networkStatusResponse is the uplink picture plus whether the router can
// actually reach the internet — being linked to a network (owning a default
// route) is not the same as having working internet, and the UI distinguishes
// the states: green = online, amber = connected-but-no-internet or behind a
// captive portal (a login page), red = offline.
type networkStatusResponse struct {
	wifi.Uplink
	Internet      bool `json:"internet"`
	CaptivePortal bool `json:"captive_portal"` // hijacked by a sign-in page
}

// handleNetworkStatus: GET /api/network/status — which uplink the router is
// actually using (ethernet vs wifi) and the live state of every candidate link.
// The AP interface is excluded: it's a downlink (hostapd), not a way out.
func (s *Server) handleNetworkStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		up, err := s.wifi.Uplink(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}

		apIface := s.cfg.Get().Wifi.ApIface
		links := up.Links[:0:0] // fresh slice, don't alias the backend's
		for _, l := range up.Links {
			if l.Iface == apIface {
				continue
			}
			links = append(links, l)
		}
		up.Links = links

		resp := networkStatusResponse{Uplink: up}
		if up.Active != "none" {
			// Prefer NetworkManager's connectivity check — it's the only thing that
			// can tell "online" apart from "behind a captive portal (login page)".
			// When it's disabled/unknown, fall back to a direct reachability probe.
			switch conn, _ := s.wifi.Connectivity(ctx); conn {
			case "full":
				resp.Internet = true
			case "portal":
				resp.CaptivePortal = true
			case "unknown":
				resp.Internet = probeInternet(ctx)
			}
		}
		respondJSON(w, http.StatusOK, resp)
	}
}

// probeInternet reports whether the router can reach the public internet, not
// just hold a default route. It opens a short TCP connection to a couple of
// well-known DNS resolvers on :53; the first success means "online". This is
// cheap (about one round-trip) and independent of DNS resolution and HTTP.
func probeInternet(ctx context.Context) bool {
	for _, host := range []string{"1.1.1.1:53", "8.8.8.8:53"} {
		d := net.Dialer{Timeout: 1500 * time.Millisecond}
		c, err := d.DialContext(ctx, "tcp", host)
		if err == nil {
			_ = c.Close()
			return true
		}
	}
	return false
}

// handleWifiStatus: GET /api/wifi/status — the state of the upstream Wi-Fi
// client link specifically (is it configured, connected, to what, how strong).
func (s *Server) handleWifiStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		iface := s.cfg.Get().Wifi.UpstreamIface
		resp := wifiStatusResponse{Configured: iface != "", Iface: iface}
		if !resp.Configured {
			respondJSON(w, http.StatusOK, resp)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		up, err := s.wifi.Uplink(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		if link := findLink(up.Links, iface); link != nil {
			resp.Connected = link.State == "connected"
			resp.SSID = link.SSID
			resp.Signal = link.Signal
			resp.IPv4 = link.IPv4
		}
		respondJSON(w, http.StatusOK, resp)
	}
}

// wifiStatusResponse is the upstream Wi-Fi link view.
type wifiStatusResponse struct {
	Configured bool   `json:"configured"` // an upstream wifi interface is assigned
	Iface      string `json:"iface"`
	Connected  bool   `json:"connected"`
	SSID       string `json:"ssid"`
	Signal     int    `json:"signal"` // 0–100
	IPv4       string `json:"ipv4"`
}

// findLink returns the link for iface, or nil.
func findLink(links []wifi.UplinkLink, iface string) *wifi.UplinkLink {
	for i := range links {
		if links[i].Iface == iface {
			return &links[i]
		}
	}
	return nil
}
