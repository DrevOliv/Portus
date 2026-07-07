//go:build linux

package wifi

import (
	"context"
	"fmt"
	"time"

	gnm "github.com/Wifx/gonetworkmanager/v2"
)

// NM_WIFI_DEVICE_CAP_AP: bit in a wireless device's capabilities meaning the
// radio can run as an access point.
const nmWifiCapAP = 0x400

// nmBackend is the real Backend, talking to NetworkManager over D-Bus.
type nmBackend struct {
	nm gnm.NetworkManager
}

// NewBackend connects to the system NetworkManager. On non-Linux builds a stub
// version returns an error instead (see nm_other.go).
func NewBackend() (Backend, error) {
	nm, err := gnm.NewNetworkManager()
	if err != nil {
		return nil, fmt.Errorf("connecting to NetworkManager: %w", err)
	}
	return &nmBackend{nm: nm}, nil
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
		networks = append(networks, Network{
			SSID:     ssid,
			Signal:   int(strength),
			Security: securityLabel(gnm.Nm80211APSec(rsn), gnm.Nm80211APSec(wpa)),
		})
	}
	return dedupeStrongest(networks), nil
}

func (b *nmBackend) Connect(ctx context.Context, ssid, password, iface string) error {
	dev, err := b.deviceByIface(iface)
	if err != nil {
		return err
	}

	// Build a connection template; NetworkManager fills in the rest.
	connection := map[string]map[string]any{
		"802-11-wireless": {
			"ssid": []byte(ssid),
		},
	}
	if password != "" {
		connection["802-11-wireless-security"] = map[string]any{
			"key-mgmt": "wpa-psk",
			"psk":      password,
		}
	}

	active, err := b.nm.AddAndActivateConnection(connection, dev)
	if err != nil {
		return fmt.Errorf("connecting to %q: %w", ssid, err)
	}
	// AddAndActivateConnection returns the instant NM *starts* connecting, so
	// wait for the new connection to actually finish activating (or fail). This
	// is what lets the UI report a truthful result instead of "connected" while
	// the handshake is still in flight.
	return waitForActivation(ctx, active, ssid)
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

// securityLabel maps NetworkManager's RSN/WPA flag bitmasks to a short label.
func securityLabel(rsn, wpa gnm.Nm80211APSec) string {
	switch {
	case rsn&gnm.Nm80211APSecKeyMgmtSAE != 0:
		return "WPA3"
	case rsn != 0:
		return "WPA2"
	case wpa != 0:
		return "WPA"
	default:
		return "Open"
	}
}
