//go:build linux

package wifi

import (
	"context"
	"fmt"

	gnm "github.com/Wifx/gonetworkmanager/v2"
)

// Uplink derives the internet-uplink picture from NetworkManager: the primary
// connection (whoever owns the default route) plus every ethernet/wifi link's
// live state. The AP interface is unmanaged by NM, so it naturally shows up here
// as "unmanaged" — callers filter it out by interface name.
func (b *nmBackend) Uplink(_ context.Context) (Uplink, error) {
	up := Uplink{Active: "none"}

	// PrimaryConnectionType is "" when nothing holds the default route, so it's a
	// safe way to decide the active kind without dereferencing a nil connection.
	if t, err := b.nm.GetPropertyPrimaryConnectionType(); err == nil {
		up.Active = uplinkKind(t)
	}
	if up.Active != "none" {
		if prim, err := b.nm.GetPropertyPrimaryConnection(); err == nil && prim != nil {
			if devs, err := prim.GetPropertyDevices(); err == nil && len(devs) > 0 {
				up.Iface, _ = devs[0].GetPropertyInterface()
			}
			if ip, err := prim.GetPropertyIP4Config(); err == nil && ip != nil {
				up.Gateway, _ = ip.GetPropertyGateway()
				up.IPv4 = firstAddress(ip)
			}
		}
	}

	devs, err := b.nm.GetDevices()
	if err != nil {
		return up, fmt.Errorf("listing devices: %w", err)
	}
	for _, d := range devs {
		t, err := d.GetPropertyDeviceType()
		if err != nil {
			continue
		}
		var kind string
		switch t {
		case gnm.NmDeviceTypeEthernet:
			kind = "ethernet"
		case gnm.NmDeviceTypeWifi:
			kind = "wifi"
		default:
			continue // not an uplink candidate
		}

		name, _ := d.GetPropertyInterface()
		link := UplinkLink{Iface: name, Type: kind, Primary: name != "" && name == up.Iface}
		if st, err := d.GetPropertyState(); err == nil {
			link.State = deviceStateLabel(st)
		}
		if ipc, err := d.GetPropertyIP4Config(); err == nil && ipc != nil {
			link.IPv4 = firstAddress(ipc)
		}

		switch t {
		case gnm.NmDeviceTypeEthernet:
			if wired, err := gnm.NewDeviceWired(d.GetPath()); err == nil {
				link.Carrier, _ = wired.GetPropertyCarrier()
			}
		case gnm.NmDeviceTypeWifi:
			if wl, err := gnm.NewDeviceWireless(d.GetPath()); err == nil {
				if ap, err := wl.GetPropertyActiveAccessPoint(); err == nil && ap != nil {
					link.SSID, _ = ap.GetPropertySSID()
					if s, err := ap.GetPropertyStrength(); err == nil {
						link.Signal = int(s)
					}
					link.Carrier = link.SSID != "" // associated to a network
				}
			}
		}
		up.Links = append(up.Links, link)
	}
	return up, nil
}

// uplinkKind maps a NetworkManager connection type to our coarse label.
func uplinkKind(nmType string) string {
	switch nmType {
	case "802-3-ethernet":
		return "ethernet"
	case "802-11-wireless":
		return "wifi"
	default:
		return "none"
	}
}

// firstAddress returns the first IPv4 address of an IP4Config, or "".
func firstAddress(ip gnm.IP4Config) string {
	addrs, err := ip.GetPropertyAddressData()
	if err != nil || len(addrs) == 0 {
		return ""
	}
	return addrs[0].Address
}

// deviceStateLabel condenses NM's device states to the handful the UI cares about.
func deviceStateLabel(s gnm.NmDeviceState) string {
	switch s {
	case gnm.NmDeviceStateActivated:
		return "connected"
	case gnm.NmDeviceStateDisconnected:
		return "disconnected"
	case gnm.NmDeviceStateUnavailable:
		return "unavailable" // e.g. ethernet with no carrier, wifi radio off
	case gnm.NmDeviceStateUnmanaged:
		return "unmanaged" // e.g. the AP interface handed to hostapd
	default:
		return "connecting"
	}
}
