package api

import (
	"context"
	"net/http"
	"time"

	"portable-router/internal/wifi"
)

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

		respondJSON(w, http.StatusOK, up)
	}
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
