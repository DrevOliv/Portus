// Package config is the desired-state document for the whole daemon — the
// single source of truth, analogous to OpenWrt's UCI. Settings are changed
// through a Store, which persists them atomically to disk; a separate Apply()
// step (added later) renders these values into the concrete service configs
// (hostapd.conf, dnsmasq.conf, ...) and reloads them.
package config

// Config is the entire persisted state, serialized as one JSON document.
type Config struct {
	// SetupComplete gates the first-boot wizard: while false the daemon serves
	// only the setup + detection endpoints; the POST /api/setup handler flips it
	// true once the user finishes configuring the device.
	SetupComplete bool `json:"setup_complete"`

	Auth    Auth    `json:"auth"`
	Wifi    Wifi    `json:"wifi"`
	Rsync   Rsync   `json:"rsync"`
	Adblock Adblock `json:"adblock"`
}

// Adblock is the DNS-level ad/tracker blocking served to AP clients. When
// enabled, the daemon feeds dnsmasq a curated blocklist (HaGeZi's "Normal"
// list, in native dnsmasq format) so blocked domains resolve to NXDOMAIN for
// every device on the hotspot — no per-client configuration needed. Disabled by
// default; the list is downloaded on first enable and refreshed by the updater.
type Adblock struct {
	Enabled bool `json:"enabled"`
}

// Rsync is the persistent "rsync settings": the flags, bandwidth cap, and
// destination server shared by every backup job. Jobs themselves are ephemeral
// (in-memory, run-once) and are not stored here — only this shared setup is.
type Rsync struct {
	// Flags is the rsync flag set applied to every job. Empty means the daemon
	// falls back to its built-in default set (jobs.DefaultFlags).
	Flags []string `json:"flags"`
	// BwLimit caps the transfer rate (rsync --bwlimit value, e.g. "5m"); empty
	// is unlimited. Global because it protects the WAN uplink shared with clients.
	BwLimit string `json:"bwlimit"`
	// Server is the destination SSH server backups copy to.
	Server RsyncServer `json:"server"`
}

// RsyncServer is the destination SSH endpoint for backups.
type RsyncServer struct {
	Host string `json:"host"`
	User string `json:"user"`
	Port int    `json:"port"` // 0 => ssh default (22)
}

// Auth holds the admin credentials. PasswordHash is a scrypt hash (see
// internal/auth) and is empty until the setup wizard sets it.
type Auth struct {
	PasswordHash string `json:"password_hash"`
}

// Wifi holds the interface-role assignments and the access-point settings.
//
// The two interface fields are the answer to "which interface does what": they
// are assigned per-device (detected on first boot, overridable in the UI)
// rather than hardcoded, because a flashed image can't know the hardware.
type Wifi struct {
	ApIface       string `json:"ap_iface"`       // interface hostapd broadcasts on
	UpstreamIface string `json:"upstream_iface"` // interface nmcli joins upstream wifi on ("" = upstream is ethernet)
	ApSSID        string `json:"ap_ssid"`        // the network name the Pi broadcasts
	ApPassword    string `json:"ap_password"`    // its WPA2 passphrase
	Country       string `json:"country"`        // regulatory domain (hostapd country_code), e.g. "US"
}

// Defaults returns the config used on a brand-new device before detection or
// the user has set anything. ApIface defaults to the Pi's built-in radio;
// UpstreamIface is empty (assume ethernet upstream until told otherwise).
func Defaults() Config {
	return Config{
		Wifi: Wifi{
			ApIface:       "wlan0",
			UpstreamIface: "",
			ApSSID:        "Portus",
			ApPassword:    "",
		},
	}
}
