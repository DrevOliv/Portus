package apnet

import (
	"fmt"

	"portus/internal/config"
)

// AP network layout. Fixed for now; could become configurable later.
const (
	apGateway     = "192.168.4.1"
	apGatewayCIDR = "192.168.4.1/24"
	apSubnetCIDR  = "192.168.4.0/24"
	apDHCPStart   = "192.168.4.10"
	apDHCPEnd     = "192.168.4.100"
	apNetmask     = "255.255.255.0"
)

// renderHostapd builds hostapd.conf from the desired-state config. Pure function
// (config in, text out) so it can be unit-tested against golden output.
//
// An empty ApPassword renders an *open* (unencrypted) network: the WPA block is
// omitted entirely, leaving just Open System auth. That's used for the first-boot
// setup hotspot so a phone can join in one tap — the way consumer routers present
// their initial configuration network. A configured AP always has a passphrase
// (the API enforces a WPA2-minimum length), so it never takes the open path.
func renderHostapd(w config.Wifi) string {
	conf := fmt.Sprintf(`# Managed by portus — do not edit by hand.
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
`, w.ApIface, w.ApSSID, w.Country)

	if w.ApPassword == "" {
		return conf
	}
	return conf + fmt.Sprintf(`wpa=2
wpa_key_mgmt=WPA-PSK
rsn_pairwise=CCMP
wpa_passphrase=%s
`, w.ApPassword)
}

// renderDnsmasq builds the dnsmasq drop-in that serves DHCP on the AP subnet.
//
// A non-empty blocklistPath turns on DNS adblocking: dnsmasq loads that file via
// conf-file. The file is HaGeZi's list in native dnsmasq format (lines of
// `local=/domain/`, which answer NXDOMAIN), so no translation is needed here —
// every AP client already resolves through dnsmasq (dhcp-option 6 above points
// them at the gateway), so the filtering applies to the whole hotspot at once.
func renderDnsmasq(apIface, blocklistPath string) string {
	conf := fmt.Sprintf(`# Managed by portus — do not edit by hand.
interface=%s
bind-interfaces
dhcp-range=%s,%s,%s,24h
dhcp-option=3,%s
dhcp-option=6,%s
`, apIface, apDHCPStart, apDHCPEnd, apNetmask, apGateway, apGateway)
	if blocklistPath != "" {
		conf += fmt.Sprintf("conf-file=%s\n", blocklistPath)
	}
	return conf
}

// renderNftables builds the nftables ruleset that masquerades AP-client traffic
// out of the Pi. Without it, clients associate, take a DHCP lease and can reach
// the Pi itself, but everything they send onward leaves carrying a 192.168.4.x
// source address the upstream network has no route back to — so nothing past the
// Pi ever answers.
//
// The masquerade matches the AP subnet rather than a named uplink interface, so
// it keeps working when the uplink moves (ethernet to wifi, or a reconnect)
// without being re-rendered. Excluding the AP subnet as a destination leaves
// client-to-client traffic un-NATed.
//
// `add` before `delete` makes the delete safe on a first run, and all three
// statements apply as one `nft -f` transaction, so the table is swapped with no
// window in which NAT is missing. `flush table` would leave stale chains behind.
//
// There is no filter chain: the image sets ip_forward=1 and the kernel's default
// forward policy is accept, so a `policy accept` chain here would do nothing.
// Adding one with `policy drop` would blackhole tailscale's and docker's
// forwarded traffic, since base chains from every table run at the same hook.
func renderNftables() string {
	return fmt.Sprintf(`# Managed by portus — do not edit by hand.
add table inet portus
delete table inet portus
table inet portus {
	chain postrouting {
		type nat hook postrouting priority srcnat; policy accept;
		ip saddr %s ip daddr != %s masquerade
	}
}
`, apSubnetCIDR, apSubnetCIDR)
}

// renderUnmanaged builds the NetworkManager drop-in that stops NM from managing
// the AP interface, so hostapd can own it.
func renderUnmanaged(apIface string) string {
	return fmt.Sprintf("[keyfile]\nunmanaged-devices=interface-name:%s\n", apIface)
}
