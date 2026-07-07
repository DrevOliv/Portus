//go:build linux

package wifi

import (
	"context"
	"fmt"
	"sort"
	"time"

	gnm "github.com/Wifx/gonetworkmanager/v2"
)

// NM_WIFI_DEVICE_CAP_AP: bit in a wireless device's capabilities meaning the
// radio can run as an access point.
const nmWifiCapAP = 0x400

// nmBackend is the real Backend, talking to NetworkManager over D-Bus.
type nmBackend struct {
	nm       gnm.NetworkManager
	settings gnm.Settings // the store of saved connection profiles
}

// NewBackend connects to the system NetworkManager. On non-Linux builds a stub
// version returns an error instead (see nm_other.go).
func NewBackend() (Backend, error) {
	nm, err := gnm.NewNetworkManager()
	if err != nil {
		return nil, fmt.Errorf("connecting to NetworkManager: %w", err)
	}
	settings, err := gnm.NewSettings()
	if err != nil {
		return nil, fmt.Errorf("connecting to NetworkManager settings: %w", err)
	}
	return &nmBackend{nm: nm, settings: settings}, nil
}

// wirelessDevices returns all Wi-Fi devices NetworkManager knows about.
func (b *nmBackend) wirelessDevices() ([]gnm.Device, error) {
	devs, err := b.nm.GetDevices()
	if err != nil {
		return nil, fmt.Errorf("listing devices: %w", err)
	}
	var wifi []gnm.Device
	for _, d := range devs {
		if t, err := d.GetPropertyDeviceType(); err == nil && t == gnm.NmDeviceTypeWifi {
			wifi = append(wifi, d)
		}
	}
	return wifi, nil
}

// EnsureWirelessEnabled turns NetworkManager's soft WiFi switch on if it's off.
// While it's off, wifi devices are "unavailable" (down) and can't scan/connect.
// Called once at boot as part of bringing the system to its desired state, so
// we never depend on someone having run `nmcli radio wifi on`.
func (b *nmBackend) EnsureWirelessEnabled(_ context.Context) error {
	on, err := b.nm.GetPropertyWirelessEnabled()
	if err != nil {
		return fmt.Errorf("reading wireless-enabled state: %w", err)
	}
	if !on {
		if err := b.nm.SetPropertyWirelessEnabled(true); err != nil {
			return fmt.Errorf("enabling wifi: %w", err)
		}
	}
	return nil
}

// deviceByIface finds the Wi-Fi device with the given interface name.
func (b *nmBackend) deviceByIface(iface string) (gnm.Device, error) {
	devs, err := b.wirelessDevices()
	if err != nil {
		return nil, err
	}
	for _, d := range devs {
		if name, err := d.GetPropertyInterface(); err == nil && name == iface {
			return d, nil
		}
	}
	return nil, fmt.Errorf("no wireless interface %q", iface)
}

func (b *nmBackend) Interfaces(_ context.Context) ([]Interface, error) {
	devs, err := b.wirelessDevices()
	if err != nil {
		return nil, err
	}
	ifaces := make([]Interface, 0, len(devs))
	for _, d := range devs {
		name, err := d.GetPropertyInterface()
		if err != nil {
			continue
		}
		apCapable := false
		if w, err := gnm.NewDeviceWireless(d.GetPath()); err == nil {
			if caps, err := w.GetPropertyWirelessCapabilities(); err == nil {
				apCapable = caps&nmWifiCapAP != 0
			}
		}
		ifaces = append(ifaces, Interface{Name: name, APCapable: apCapable})
	}
	return ifaces, nil
}

func (b *nmBackend) Scan(ctx context.Context, iface string) ([]Network, error) {
	dev, err := b.deviceByIface(iface)
	if err != nil {
		return nil, err
	}
	w, err := gnm.NewDeviceWireless(dev.GetPath())
	if err != nil {
		return nil, err
	}

	// RequestScan is asynchronous. If we read the access points immediately we
	// get the stale (possibly empty) cache, so trigger a scan and then wait for
	// the LastScan timestamp to advance before reading the results.
	before, _ := w.GetPropertyLastScan()
	_ = w.RequestScan() // may be rate-limited/already scanning; wait either way
	waitForScan(ctx, w, before)

	aps, err := w.GetAccessPoints()
	if err != nil {
		return nil, fmt.Errorf("reading access points: %w", err)
	}

	networks := make([]Network, 0, len(aps))
	for _, ap := range aps {
		ssid, err := ap.GetPropertySSID()
		if err != nil || ssid == "" {
			continue
		}
		strength, _ := ap.GetPropertyStrength()
		rsn, _ := ap.GetPropertyRSNFlags()
		wpa, _ := ap.GetPropertyWPAFlags()
		label, enterprise := securityLabel(gnm.Nm80211APSec(rsn), gnm.Nm80211APSec(wpa))
		networks = append(networks, Network{
			SSID:       ssid,
			Signal:     int(strength),
			Security:   label,
			Enterprise: enterprise,
		})
	}
	return dedupeStrongest(networks), nil
}

func (b *nmBackend) Connect(ctx context.Context, p ConnectParams) error {
	dev, err := b.deviceByIface(p.Iface)
	if err != nil {
		return err
	}

	// Build a connection template; NetworkManager fills in the rest.
	connection := map[string]map[string]any{
		"802-11-wireless": {
			"ssid": []byte(p.SSID),
		},
	}
	switch {
	case p.enterprise():
		// WPA-Enterprise (802.1X/EAP): username + password checked by a RADIUS
		// server through an EAP tunnel. PEAP/TTLS with MSCHAPv2 is the common
		// username/password combination (eduroam, most corporate networks).
		eap := p.EAP
		if eap == "" {
			eap = "peap"
		}
		phase2 := p.Phase2
		if phase2 == "" {
			phase2 = "mschapv2"
		}
		connection["802-11-wireless-security"] = map[string]any{"key-mgmt": "wpa-eap"}
		x := map[string]any{
			"eap":         []string{eap},
			"identity":    p.Identity,
			"password":    p.Password,
			"phase2-auth": phase2,
		}
		if p.AnonymousIdentity != "" {
			x["anonymous-identity"] = p.AnonymousIdentity
		}
		connection["802-1x"] = x
	case p.Password != "":
		connection["802-11-wireless-security"] = map[string]any{
			"key-mgmt": "wpa-psk",
			"psk":      p.Password,
		}
	}

	// AddAndActivateConnection always creates a *new* saved profile, so without
	// this every reconnect to the same network would leave another duplicate in
	// the saved list. Delete any existing profiles for this SSID first, so a
	// reconnect updates the network in place (and self-heals past duplicates).
	b.removeProfilesForSSID(p.SSID)

	active, err := b.nm.AddAndActivateConnection(connection, dev)
	if err != nil {
		return fmt.Errorf("connecting to %q: %w", p.SSID, err)
	}
	// AddAndActivateConnection returns the instant NM *starts* connecting, so
	// wait for the new connection to actually finish activating (or fail). This
	// is what lets the UI report a truthful result instead of "connected" while
	// the handshake is still in flight.
	return waitForActivation(ctx, active, p.SSID)
}

// SavedConnections lists NetworkManager's remembered Wi-Fi profiles, marking the
// one that's currently active so the UI can show "in use".
func (b *nmBackend) SavedConnections(_ context.Context) ([]SavedConnection, error) {
	conns, err := b.settings.ListConnections()
	if err != nil {
		return nil, fmt.Errorf("listing saved connections: %w", err)
	}

	// Collect the UUIDs of the connections currently activated, to flag "in use".
	activeUUID := map[string]bool{}
	if acs, err := b.nm.GetPropertyActiveConnections(); err == nil {
		for _, ac := range acs {
			if u, err := ac.GetPropertyUUID(); err == nil {
				activeUUID[u] = true
			}
		}
	}

	// NetworkManager can hold several profiles for the same SSID (a reconnect used
	// to add a new one). The user thinks of that as one network, so collapse them
	// by SSID: auto-join/active are ORed across the group, and the active profile
	// (else the first) provides the representative UUID that Forget/auto-join act
	// through — those operations cascade to every profile for the SSID.
	bySSID := map[string]*SavedConnection{}
	for _, c := range conns {
		s, err := c.GetSettings()
		if err != nil {
			continue
		}
		conn := s["connection"]
		if conn == nil {
			continue
		}
		if t, _ := conn["type"].(string); t != "802-11-wireless" {
			continue // only Wi-Fi profiles
		}
		uuid, _ := conn["uuid"].(string)
		name, _ := conn["id"].(string)
		ssid := ssidFromSettings(s)
		key := ssid
		if key == "" {
			key = name // hidden network: fall back to the profile name
		}
		active := activeUUID[uuid]

		if g := bySSID[key]; g != nil {
			g.Autoconnect = g.Autoconnect || autoconnectEnabled(conn)
			if active {
				g.Active = true
				g.UUID = uuid // prefer the active profile as the representative
			}
			continue
		}
		bySSID[key] = &SavedConnection{
			UUID:        uuid,
			Name:        name,
			SSID:        ssid,
			Security:    savedSecurityLabel(s),
			Autoconnect: autoconnectEnabled(conn),
			Active:      active,
		}
	}

	out := make([]SavedConnection, 0, len(bySSID))
	for _, g := range bySSID {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// removeProfilesForSSID deletes every saved Wi-Fi profile for ssid. Used before
// (re)connecting so profiles are replaced in place instead of piling up.
func (b *nmBackend) removeProfilesForSSID(ssid string) {
	conns, err := b.settings.ListConnections()
	if err != nil {
		return
	}
	for _, c := range conns {
		if s, err := c.GetSettings(); err == nil && ssidFromSettings(s) == ssid {
			_ = c.Delete()
		}
	}
}

// ssidForUUID returns the SSID of a saved profile.
func (b *nmBackend) ssidForUUID(uuid string) (string, error) {
	c, err := b.settings.GetConnectionByUUID(uuid)
	if err != nil {
		return "", err
	}
	s, err := c.GetSettings()
	if err != nil {
		return "", err
	}
	return ssidFromSettings(s), nil
}

// SetAutoconnect enables or disables auto-join for a network, applied to every
// saved profile with the given profile's SSID (so it holds even if duplicate
// profiles exist). Stored secrets are preserved by the update — the same thing
// `nmcli connection modify … connection.autoconnect` does.
func (b *nmBackend) SetAutoconnect(_ context.Context, uuid string, enabled bool) error {
	ssid, err := b.ssidForUUID(uuid)
	if err != nil {
		return fmt.Errorf("no saved connection %q", uuid)
	}
	conns, err := b.settings.ListConnections()
	if err != nil {
		return fmt.Errorf("listing saved connections: %w", err)
	}
	found := false
	for _, c := range conns {
		s, err := c.GetSettings()
		if err != nil || ssidFromSettings(s) != ssid {
			continue
		}
		if s["connection"] == nil {
			s["connection"] = map[string]any{}
		}
		s["connection"]["autoconnect"] = enabled
		if err := c.Update(s); err != nil {
			return fmt.Errorf("updating connection: %w", err)
		}
		found = true
	}
	if !found {
		return fmt.Errorf("no saved connection %q", uuid)
	}
	return nil
}

// ForgetConnection forgets a network: it deletes every saved profile sharing the
// given profile's SSID, so no duplicate is left behind.
func (b *nmBackend) ForgetConnection(_ context.Context, uuid string) error {
	if uuid == "" {
		return fmt.Errorf("uuid is required")
	}
	ssid, err := b.ssidForUUID(uuid)
	if err != nil || ssid == "" {
		// Couldn't resolve an SSID — fall back to deleting just this profile.
		c, e := b.settings.GetConnectionByUUID(uuid)
		if e != nil {
			return fmt.Errorf("no saved connection %q", uuid)
		}
		return c.Delete()
	}
	b.removeProfilesForSSID(ssid)
	return nil
}

// ssidFromSettings pulls the SSID (stored as raw bytes) out of a connection's
// settings, or "" if absent.
func ssidFromSettings(s gnm.ConnectionSettings) string {
	w := s["802-11-wireless"]
	if w == nil {
		return ""
	}
	if raw, ok := w["ssid"].([]byte); ok {
		return string(raw)
	}
	return ""
}

// savedSecurityLabel summarizes a saved profile's security from its settings.
func savedSecurityLabel(s gnm.ConnectionSettings) string {
	if s["802-1x"] != nil {
		return "Enterprise"
	}
	sec := s["802-11-wireless-security"]
	if sec == nil {
		return "Open"
	}
	switch km, _ := sec["key-mgmt"].(string); km {
	case "wpa-psk":
		return "WPA/WPA2"
	case "sae":
		return "WPA3"
	case "wpa-eap":
		return "Enterprise"
	default:
		return "Secured"
	}
}

// autoconnectEnabled reads the "connection.autoconnect" flag; NetworkManager's
// default when unset is true.
func autoconnectEnabled(conn map[string]any) bool {
	if v, ok := conn["autoconnect"].(bool); ok {
		return v
	}
	return true
}

// Connectivity reports NetworkManager's internet-reachability check, which is
// what distinguishes "online" from "behind a captive portal" (the login-page
// networks) — a distinction a plain reachability probe can't make.
func (b *nmBackend) Connectivity(_ context.Context) (string, error) {
	c, err := b.nm.GetPropertyConnectivity()
	if err != nil {
		return "unknown", err
	}
	switch c {
	case gnm.NmConnectivityFull:
		return "full", nil
	case gnm.NmConnectivityPortal:
		return "portal", nil
	case gnm.NmConnectivityLimited:
		return "limited", nil
	case gnm.NmConnectivityNone:
		return "none", nil
	default:
		return "unknown", nil
	}
}

// waitForActivation blocks until the active connection reaches its final state:
// nil once it's Activated (the link is really up), an error if it Deactivates
// (typically a wrong password), or an error if the context expires first.
func waitForActivation(ctx context.Context, active gnm.ActiveConnection, ssid string) error {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	for {
		if st, err := active.GetPropertyState(); err == nil {
			switch st {
			case gnm.NmActiveConnectionStateActivated:
				return nil
			case gnm.NmActiveConnectionStateDeactivated:
				return fmt.Errorf("could not connect to %q — check the password", ssid)
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out connecting to %q", ssid)
		case <-ticker.C:
		}
	}
}

func (b *nmBackend) Disconnect(_ context.Context, iface string) error {
	dev, err := b.deviceByIface(iface)
	if err != nil {
		return err
	}
	if err := dev.Disconnect(); err != nil {
		return fmt.Errorf("disconnecting %s: %w", iface, err)
	}
	return nil
}

func (b *nmBackend) SetManaged(_ context.Context, iface string, managed bool) error {
	dev, err := b.deviceByIface(iface)
	if err != nil {
		return err
	}
	if err := dev.SetPropertyManaged(managed); err != nil {
		return fmt.Errorf("setting %s managed=%v: %w", iface, managed, err)
	}
	return nil
}

// waitForScan blocks until the device reports a newer LastScan than before, or
// until the context/an internal safety deadline fires. LastScan is a
// CLOCK_BOOTTIME timestamp in ms (or -1 if never scanned), so any change means a
// fresh scan completed and the access-point list is populated.
func waitForScan(ctx context.Context, w gnm.DeviceWireless, before int64) {
	// Cap the wait at 8s, but also honour the caller's ctx (whichever is sooner).
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if last, err := w.GetPropertyLastScan(); err == nil && last != before {
				return
			}
		}
	}
}

// securityLabel maps NetworkManager's RSN/WPA flag bitmasks to a short label and
// reports whether the network is WPA-Enterprise (802.1X) — the "-Enterprise"
// variants need a username/password (or certificate), not a shared passphrase.
func securityLabel(rsn, wpa gnm.Nm80211APSec) (label string, enterprise bool) {
	enterprise = (rsn|wpa)&gnm.Nm80211APSecKeyMgmt8021X != 0
	switch {
	case rsn&gnm.Nm80211APSecKeyMgmtSAE != 0:
		label = "WPA3"
	case rsn != 0:
		label = "WPA2"
	case wpa != 0:
		label = "WPA"
	default:
		label = "Open"
	}
	if enterprise {
		label += "-Enterprise"
	}
	return label, enterprise
}
