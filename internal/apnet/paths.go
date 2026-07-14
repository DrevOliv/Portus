// Package apnet brings up the access point: it renders the concrete service
// configs (hostapd, dnsmasq, NetworkManager-unmanaged) from the desired-state
// config and converges the services idempotently. This is the reconcile step —
// safe to re-run on every boot or config change.
package apnet

import "path/filepath"

// Paths is where the rendered config files are written. In production these are
// the real /etc locations; tests and the dev server point them at a temp dir so
// nothing touches the host.
type Paths struct {
	HostapdConf   string // hostapd's config
	DnsmasqConf   string // dnsmasq drop-in for the AP's DHCP range
	NMUnmanaged   string // NetworkManager drop-in marking the AP iface unmanaged
	DnsmasqLeases string // dnsmasq's DHCP lease database (read to list AP clients)
	Blocklist     string // downloaded DNS adblock list dnsmasq loads via conf-file
}

// DefaultPaths returns the real on-Pi locations.
func DefaultPaths() Paths {
	return Paths{
		HostapdConf:   "/etc/hostapd/hostapd.conf",
		DnsmasqConf:   "/etc/dnsmasq.d/portus.conf",
		NMUnmanaged:   "/etc/NetworkManager/conf.d/unmanaged.conf",
		DnsmasqLeases: "/var/lib/misc/dnsmasq.leases",  // dnsmasq's default lease file
		Blocklist:     "/var/lib/portus/blocklist.txt", // data, not config — kept out of /etc
	}
}

// PathsUnder roots all the config files under dir, for dev/tests.
func PathsUnder(dir string) Paths {
	return Paths{
		HostapdConf:   filepath.Join(dir, "hostapd/hostapd.conf"),
		DnsmasqConf:   filepath.Join(dir, "dnsmasq.d/portus.conf"),
		NMUnmanaged:   filepath.Join(dir, "NetworkManager/conf.d/unmanaged.conf"),
		DnsmasqLeases: filepath.Join(dir, "dnsmasq.leases"),
		Blocklist:     filepath.Join(dir, "blocklist.txt"),
	}
}
