package wifi

import "context"

// ConnectCall records one Connect invocation so tests can assert on it.
type ConnectCall struct {
	SSID     string
	Password string
	Iface    string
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

	UplinkResult *Uplink // if set, Uplink returns it (else a plausible default)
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
			{SSID: "Cafe Free", Signal: 54, Security: "Open"},
			{SSID: "Neighbour", Signal: 37, Security: "WPA3"},
		},
	}
}

func (f *FakeBackend) Interfaces(_ context.Context) ([]Interface, error) {
	return f.Ifaces, nil
}

func (f *FakeBackend) Scan(_ context.Context, _ string) ([]Network, error) {
	return dedupeStrongest(f.Networks), nil
}

func (f *FakeBackend) Connect(_ context.Context, ssid, password, iface string) error {
	f.ConnectCalls = append(f.ConnectCalls, ConnectCall{SSID: ssid, Password: password, Iface: iface})
	return f.ConnectErr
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
