// Package wifi manages the upstream Wi-Fi connection and interface discovery.
//
// It talks to NetworkManager, but only through the Backend interface, so the
// real D-Bus implementation (Linux) can be swapped for a fake (macOS/dev/tests).
// This is the "class + fake class" split: Backend is the contract, nmBackend
// and FakeBackend are the two implementations.
package wifi

import (
	"context"
	"sort"
)

// Network is a single Wi-Fi network found during a scan.
type Network struct {
	SSID       string `json:"ssid"`
	Signal     int    `json:"signal"`     // 0-100
	Security   string `json:"security"`   // "WPA2", "WPA3", "Open", "WPA2-Enterprise", ...
	Enterprise bool   `json:"enterprise"` // WPA-Enterprise (802.1X): needs a username, not a shared password
}

// ConnectParams describes an upstream Wi-Fi join. For an open or personal
// (WPA-PSK) network only SSID/Iface/Password matter. For an enterprise (802.1X)
// network Identity is set and the EAP fields describe the login; Password is
// then the account password.
type ConnectParams struct {
	SSID     string
	Iface    string
	Password string // WPA-PSK passphrase, or the enterprise account password

	// Enterprise (WPA-Enterprise / 802.1X). A non-empty Identity selects this path.
	Identity          string // account username
	AnonymousIdentity string // optional outer identity sent in the clear
	EAP               string // outer method: "peap" (default) or "ttls"
	Phase2            string // inner auth: "mschapv2" (default)
}

// enterprise reports whether these params describe an 802.1X login.
func (p ConnectParams) enterprise() bool { return p.Identity != "" }

// Interface is a wireless interface, with the AP-capability the setup wizard
// needs to assign roles.
type Interface struct {
	Name      string `json:"name"`       // e.g. "wlan0"
	APCapable bool   `json:"ap_capable"` // radio can run as an access point
}

// SavedConnection is a Wi-Fi network profile NetworkManager remembers (and may
// auto-join). The UI lists these so the user can forget ones they no longer want.
type SavedConnection struct {
	UUID        string `json:"uuid"`        // stable id used to forget it
	Name        string `json:"name"`        // NM connection id (usually the SSID)
	SSID        string `json:"ssid"`        // the network name
	Security    string `json:"security"`    // "Open" | "WPA/WPA2" | "WPA3" | "Enterprise"
	Autoconnect bool   `json:"autoconnect"` // auto-joins when in range
	Active      bool   `json:"active"`      // currently the connection in use
}

// UplinkLink is one internet-capable link (ethernet or a wifi client), with
// enough to render "which uplink is the Pi using and are the others available".
type UplinkLink struct {
	Iface   string `json:"iface"`
	Type    string `json:"type"`    // "ethernet" | "wifi"
	State   string `json:"state"`   // "connected" | "disconnected" | "unavailable" | "unmanaged" | ...
	Carrier bool   `json:"carrier"` // ethernet: cable present (always true for an associated wifi link)
	SSID    string `json:"ssid"`    // wifi: currently-joined network, "" otherwise
	Signal  int    `json:"signal"`  // wifi: 0–100, 0 otherwise
	IPv4    string `json:"ipv4"`    // primary IPv4 address, "" if none
	Primary bool   `json:"primary"` // true if this link owns the default route
}

// Uplink is the router's connection to the internet: which link is primary
// (owns the default route) plus every candidate link's live state. Derived from
// NetworkManager's PrimaryConnection, so it reflects the actual routing choice
// (e.g. ethernet preferred over wifi by route metric).
type Uplink struct {
	Active  string       `json:"active"` // "ethernet" | "wifi" | "none"
	Iface   string       `json:"iface"`  // primary link's interface
	SSID    string       `json:"ssid"`   // primary link's network, if wifi
	IPv4    string       `json:"ipv4"`   // primary link's IPv4 address
	Gateway string       `json:"gateway"`
	Links   []UplinkLink `json:"links"`
}

// Backend is everything the app needs from NetworkManager. Both the real D-Bus
// backend and the fake satisfy it.
type Backend interface {
	// Interfaces lists the wireless interfaces and their AP capability.
	Interfaces(ctx context.Context) ([]Interface, error)
	// Scan lists the networks visible on iface, strongest first.
	Scan(ctx context.Context, iface string) ([]Network, error)
	// Connect joins a network per the params: open, WPA-PSK, or WPA-Enterprise
	// (802.1X). It blocks until the connection actually activates or fails.
	Connect(ctx context.Context, p ConnectParams) error
	// Disconnect drops the active connection on iface and stops it from
	// auto-reconnecting until the user joins a network again.
	Disconnect(ctx context.Context, iface string) error
	// SetManaged tells NetworkManager whether to manage iface. Set false to hand
	// an interface to hostapd; true to give it back. Takes effect immediately but
	// is not persistent (pair it with the unmanaged.conf keyfile for that).
	SetManaged(ctx context.Context, iface string, managed bool) error
	// EnsureWirelessEnabled turns on NetworkManager's soft WiFi switch if it's
	// off. Called at boot so wifi devices are available to scan/connect.
	EnsureWirelessEnabled(ctx context.Context) error
	// Uplink reports the router's internet connection: which link is primary
	// (owns the default route) and the live state of every candidate link.
	Uplink(ctx context.Context) (Uplink, error)
	// Connectivity reports NetworkManager's view of internet reachability:
	// "full", "portal" (behind a captive portal), "limited", "none", or
	// "unknown" (connectivity checking disabled/not yet run).
	Connectivity(ctx context.Context) (string, error)
	// SavedConnections lists the remembered Wi-Fi network profiles.
	SavedConnections(ctx context.Context) ([]SavedConnection, error)
	// ForgetConnection deletes a saved Wi-Fi profile by UUID.
	ForgetConnection(ctx context.Context, uuid string) error
	// SetAutoconnect enables/disables auto-join for a saved profile by UUID.
	SetAutoconnect(ctx context.Context, uuid string, enabled bool) error
}

// PickRoles chooses default role assignments from the detected interfaces, used
// to pre-fill the setup wizard:
//
//   - AP goes on an AP-capable radio, preferring the lowest-named one (wlan0,
//     the Pi's built-in radio, the most stable choice for an AP).
//   - upstream goes on a *different* wireless interface if one exists (e.g. a USB
//     dongle). With only one radio, upstream is "" — assumed ethernet, since one
//     radio can't reliably be both an AP and a client at once.
func PickRoles(ifaces []Interface) (ap, upstream string) {
	var apCapable, allWifi []string
	for _, i := range ifaces {
		allWifi = append(allWifi, i.Name)
		if i.APCapable {
			apCapable = append(apCapable, i.Name)
		}
	}
	sort.Strings(apCapable)
	sort.Strings(allWifi)

	switch {
	case len(apCapable) > 0:
		ap = apCapable[0]
	case len(allWifi) > 0:
		ap = allWifi[0] // no AP-capable radio; best effort
	}

	for _, name := range allWifi {
		if name != ap {
			upstream = name
			break
		}
	}
	return ap, upstream
}

// dedupeStrongest collapses multiple APs with the same SSID into the strongest
// reading, and returns them sorted by signal descending. Shared by backends.
func dedupeStrongest(networks []Network) []Network {
	seen := make(map[string]Network)
	for _, n := range networks {
		if n.SSID == "" {
			continue
		}
		if existing, ok := seen[n.SSID]; !ok || n.Signal > existing.Signal {
			seen[n.SSID] = n
		}
	}
	out := make([]Network, 0, len(seen))
	for _, n := range seen {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Signal > out[j].Signal })
	return out
}
