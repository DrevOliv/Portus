package apnet

import (
	"fmt"

	"portable-router/internal/config"
)

// AP network layout. Fixed for now; could become configurable later.
const (
	apGateway     = "192.168.4.1"
	apGatewayCIDR = "192.168.4.1/24"
	apDHCPStart   = "192.168.4.10"
	apDHCPEnd     = "192.168.4.100"
	apNetmask     = "255.255.255.0"
)

// renderHostapd builds hostapd.conf from the desired-state config. Pure function
// (config in, text out) so it can be unit-tested against golden output.
func renderHostapd(w config.Wifi) string {
	return fmt.Sprintf(`# Managed by portable-router — do not edit by hand.
interface=%s
driver=nl80211
ctrl_interface=/var/run/hostapd
ctrl_interface_group=0
ssid=%s
hw_mode=g
channel=6
country_code=%s
ieee80211d=1
ieee80211n=1
wmm_enabled=1
auth_algs=1
wpa=2
wpa_key_mgmt=WPA-PSK
rsn_pairwise=CCMP
wpa_passphrase=%s
`, w.ApIface, w.ApSSID, w.Country, w.ApPassword)
}

// renderDnsmasq builds the dnsmasq drop-in that serves DHCP on the AP subnet.
func renderDnsmasq(apIface string) string {
	return fmt.Sprintf(`# Managed by portable-router — do not edit by hand.
interface=%s
bind-interfaces
dhcp-range=%s,%s,%s,24h
dhcp-option=3,%s
dhcp-option=6,%s
`, apIface, apDHCPStart, apDHCPEnd, apNetmask, apGateway, apGateway)
}

// renderUnmanaged builds the NetworkManager drop-in that stops NM from managing
// the AP interface, so hostapd can own it.
func renderUnmanaged(apIface string) string {
	return fmt.Sprintf("[keyfile]\nunmanaged-devices=interface-name:%s\n", apIface)
}
