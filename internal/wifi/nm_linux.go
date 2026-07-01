//go:build linux

package wifi

import (
	"context"
	"fmt"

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

func (b *nmBackend) Scan(_ context.Context, iface string) ([]Network, error) {
	dev, err := b.deviceByIface(iface)
	if err != nil {
		return nil, err
	}
	w, err := gnm.NewDeviceWireless(dev.GetPath())
	if err != nil {
		return nil, err
	}
	_ = w.RequestScan() // best effort; fall back to cached results either way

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

func (b *nmBackend) Connect(_ context.Context, ssid, password, iface string) error {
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

	if _, err := b.nm.AddAndActivateConnection(connection, dev); err != nil {
		return fmt.Errorf("connecting to %q: %w", ssid, err)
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
