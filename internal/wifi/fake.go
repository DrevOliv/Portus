package wifi

import "context"

// ConnectCall records one Connect invocation so tests can assert on it.
type ConnectCall struct {
	SSID     string
	Password string
	Iface    string
	Identity string // enterprise username, "" for open/PSK
}

// ManagedCall records one SetManaged invocation.
type ManagedCall struct {
	Iface   string
	Managed bool
}

// FakeBackend is the stand-in for the real NetworkManager backend. It touches
// nothing: it returns canned data and records Connect calls. Used by the dev
// server and unit tests so the whole app runs on macOS.
type FakeBackend struct {
	Ifaces   []Interface
	Networks []Network

	ConnectErr      error         // if set, Connect returns it
	ConnectCalls    []ConnectCall // history of Connect calls
	DisconnectCalls []string      // ifaces passed to Disconnect
	ManagedCalls    []ManagedCall // history of SetManaged calls

	UplinkResult       *Uplink           // if set, Uplink returns it (else a plausible default)
	ConnectivityResult string            // if set, Connectivity returns it (else "full")
	SavedConns         []SavedConnection // remembered profiles; ForgetConnection removes from here
}

// compile-time check that *FakeBackend satisfies Backend.
var _ Backend = (*FakeBackend)(nil)

// NewFakeBackend returns a fake pre-populated with a realistic device layout
// (a built-in AP-capable radio + a managed-only dongle) and a few networks.
func NewFakeBackend() *FakeBackend {
	return &FakeBackend{
		Ifaces: []Interface{
			{Name: "wlan0", APCapable: true},  // built-in
			{Name: "wlan1", APCapable: false}, // USB dongle
		},
		Networks: []Network{
			{SSID: "HomeNet", Signal: 88, Security: "WPA2"},
			{SSID: "eduroam", Signal: 72, Security: "WPA2-Enterprise", Enterprise: true},
			{SSID: "Cafe Free", Signal: 54, Security: "Open"},
			{SSID: "Neighbour", Signal: 37, Security: "WPA3"},
		},
		SavedConns: []SavedConnection{
			{UUID: "uuid-home", Name: "HomeNet", SSID: "HomeNet", Security: "WPA/WPA2", Autoconnect: true, Active: true},
			{UUID: "uuid-home2", Name: "HomeNet", SSID: "HomeNet", Security: "WPA/WPA2", Autoconnect: true}, // duplicate: collapses into one row
			{UUID: "uuid-cafe", Name: "Cafe Free", SSID: "Cafe Free", Security: "Open", Autoconnect: true},
			{UUID: "uuid-edu", Name: "eduroam", SSID: "eduroam", Security: "Enterprise", Autoconnect: true},
		},
	}
}

func (f *FakeBackend) Interfaces(_ context.Context) ([]Interface, error) {
	return f.Ifaces, nil
}

func (f *FakeBackend) Scan(_ context.Context, _ string) ([]Network, error) {
	return dedupeStrongest(f.Networks), nil
}

func (f *FakeBackend) Connect(_ context.Context, p ConnectParams) error {
	f.ConnectCalls = append(f.ConnectCalls, ConnectCall{SSID: p.SSID, Password: p.Password, Iface: p.Iface, Identity: p.Identity})
	return f.ConnectErr
}

// Connectivity returns the canned value (default "full" so the dev UI shows a
// healthy uplink). Set ConnectivityResult to "portal" to exercise the captive-
// portal UI.
func (f *FakeBackend) Connectivity(_ context.Context) (string, error) {
	if f.ConnectivityResult != "" {
		return f.ConnectivityResult, nil
	}
	return "full", nil
}

// SavedConnections collapses duplicate profiles by SSID, mirroring the real
// backend so the dev UI shows one row per network.
func (f *FakeBackend) SavedConnections(_ context.Context) ([]SavedConnection, error) {
	bySSID := map[string]*SavedConnection{}
	var out []SavedConnection
	for _, c := range f.SavedConns {
		key := c.SSID
		if key == "" {
			key = c.Name
		}
		if g := bySSID[key]; g != nil {
			g.Autoconnect = g.Autoconnect || c.Autoconnect
			if c.Active {
				g.Active = true
				g.UUID = c.UUID
			}
			continue
		}
		out = append(out, c)
		bySSID[key] = &out[len(out)-1]
	}
	return out, nil
}

func (f *FakeBackend) fakeSSIDForUUID(uuid string) string {
	for _, c := range f.SavedConns {
		if c.UUID == uuid {
			return c.SSID
		}
	}
	return ""
}

func (f *FakeBackend) ForgetConnection(_ context.Context, uuid string) error {
	ssid := f.fakeSSIDForUUID(uuid)
	out := f.SavedConns[:0:0]
	for _, c := range f.SavedConns {
		if c.UUID == uuid || (ssid != "" && c.SSID == ssid) {
			continue // drop every profile for this network
		}
		out = append(out, c)
	}
	f.SavedConns = out
	return nil
}

func (f *FakeBackend) SetAutoconnect(_ context.Context, uuid string, enabled bool) error {
	ssid := f.fakeSSIDForUUID(uuid)
	for i := range f.SavedConns {
		if f.SavedConns[i].UUID == uuid || (ssid != "" && f.SavedConns[i].SSID == ssid) {
			f.SavedConns[i].Autoconnect = enabled
		}
	}
	return nil
}

func (f *FakeBackend) Disconnect(_ context.Context, iface string) error {
	f.DisconnectCalls = append(f.DisconnectCalls, iface)
	return nil
}

func (f *FakeBackend) SetManaged(_ context.Context, iface string, managed bool) error {
	f.ManagedCalls = append(f.ManagedCalls, ManagedCall{Iface: iface, Managed: managed})
	return nil
}

func (f *FakeBackend) EnsureWirelessEnabled(_ context.Context) error {
	return nil
}

// Uplink returns a canned uplink picture. If Fake.UplinkResult is set, it's
// returned as-is; otherwise a plausible default (ethernet primary, wifi client
// idle) so the dev UI has something realistic to render.
func (f *FakeBackend) Uplink(_ context.Context) (Uplink, error) {
	if f.UplinkResult != nil {
		return *f.UplinkResult, nil
	}
	return Uplink{
		Active:  "ethernet",
		Iface:   "eth0",
		IPv4:    "192.168.1.42",
		Gateway: "192.168.1.1",
		Links: []UplinkLink{
			{Iface: "eth0", Type: "ethernet", State: "connected", Carrier: true, IPv4: "192.168.1.42", Primary: true},
			{Iface: "wlan1", Type: "wifi", State: "disconnected"},
		},
	}, nil
}
