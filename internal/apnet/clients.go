package apnet

import (
	"bufio"
	"context"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Device is a client currently connected to the access point. "Connected" is
// authoritative: it comes from hostapd's associated-station list, not the DHCP
// leases (a device that leaves still has a lease until it expires). The IP and
// hostname are enriched from the lease file, matched by MAC — so they may be
// empty for a station that associated but hasn't taken a DHCP lease yet.
type Device struct {
	MAC       string `json:"mac"`
	IP        string `json:"ip"`                // from DHCP lease, "" if none yet
	Hostname  string `json:"hostname"`          // from DHCP lease, "" if unknown
	Signal    int    `json:"signal"`            // dBm (negative), 0 if unknown
	Connected int64  `json:"connected_seconds"` // seconds associated
	RxBytes   int64  `json:"rx_bytes"`
	TxBytes   int64  `json:"tx_bytes"`
}

// Station is one associated station as reported by hostapd, before enrichment.
type Station struct {
	MAC       string
	Signal    int
	Connected int64
	RxBytes   int64
	TxBytes   int64
}

// ConnectedDevices lists the devices associated with the AP right now (from
// hostapd), enriched with IP/hostname from the DHCP leases. apIface is the
// interface hostapd runs on.
func (m *Manager) ConnectedDevices(ctx context.Context, apIface string) ([]Device, error) {
	stations, err := m.Stations(ctx, apIface)
	if err != nil {
		return nil, err
	}
	leases := m.leaseByMAC()

	devices := make([]Device, 0, len(stations))
	for _, st := range stations {
		d := Device{
			MAC:       st.MAC,
			Signal:    st.Signal,
			Connected: st.Connected,
			RxBytes:   st.RxBytes,
			TxBytes:   st.TxBytes,
		}
		if l, ok := leases[strings.ToLower(st.MAC)]; ok {
			d.IP = l.ip
			d.Hostname = l.hostname
		}
		devices = append(devices, d)
	}

	// Named devices first, then strongest signal, for a stable friendly order.
	sort.Slice(devices, func(i, j int) bool {
		if (devices[i].Hostname == "") != (devices[j].Hostname == "") {
			return devices[i].Hostname != ""
		}
		return devices[i].Signal > devices[j].Signal
	})
	return devices, nil
}

// Stations queries hostapd for the currently associated stations via
// `hostapd_cli all_sta`. If hostapd isn't running (AP down) the control socket
// is absent, so the command fails — that's treated as "no clients", not an
// error, since the caller already surfaces AP up/down separately.
func (m *Manager) Stations(ctx context.Context, apIface string) ([]Station, error) {
	if apIface == "" {
		return []Station{}, nil
	}
	res := m.run.Run(ctx, "hostapd_cli", "-i", apIface, "all_sta")
	if !res.Success {
		m.log.Debug("hostapd_cli all_sta failed (AP down?); reporting no clients",
			"iface", apIface, "stderr", firstLine(res.Stderr))
		return []Station{}, nil
	}
	return parseStations(res.Stdout), nil
}

// macLine matches a bare MAC address on its own line — the delimiter that starts
// each station block in `hostapd_cli all_sta` output.
var macLine = regexp.MustCompile(`^([0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}$`)

// parseStations parses `hostapd_cli all_sta` output. Each station is a bare MAC
// line followed by key=value attribute lines, until the next MAC (or EOF).
func parseStations(out string) []Station {
	var stations []Station
	var cur *Station

	flush := func() {
		if cur != nil {
			stations = append(stations, *cur)
		}
	}

	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if macLine.MatchString(line) {
			flush()
			cur = &Station{MAC: line}
			continue
		}
		if cur == nil {
			continue // attribute before any MAC — ignore
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "signal": // may be "-52" or "-52 -60 ..." (per-chain); take the first
			cur.Signal = atoiFirst(val)
		case "connected_time":
			cur.Connected, _ = strconv.ParseInt(val, 10, 64)
		case "rx_bytes":
			cur.RxBytes, _ = strconv.ParseInt(val, 10, 64)
		case "tx_bytes":
			cur.TxBytes, _ = strconv.ParseInt(val, 10, 64)
		}
	}
	flush()
	return stations
}

// atoiFirst parses the first whitespace-separated integer in s (hostapd's signal
// can carry multiple per-antenna values), returning 0 on failure.
func atoiFirst(s string) int {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(fields[0])
	return n
}

// lease is a single active DHCP lease (internal; enrichment source only).
type lease struct {
	ip       string
	hostname string
}

// leaseByMAC reads dnsmasq's lease database into a MAC→lease map, skipping
// expired entries. A missing lease file yields an empty map (not an error).
//
// Lease line format (dnsmasq): "<expiry> <mac> <ip> <hostname> <client-id>",
// where expiry is unix seconds (0 = infinite).
func (m *Manager) leaseByMAC() map[string]lease {
	leases := map[string]lease{}
	f, err := os.Open(m.paths.DnsmasqLeases)
	if err != nil {
		return leases
	}
	defer f.Close()

	now := time.Now().Unix()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		if expires, _ := strconv.ParseInt(fields[0], 10, 64); expires != 0 && expires < now {
			continue
		}
		host := ""
		if len(fields) >= 4 && fields[3] != "*" {
			host = fields[3]
		}
		leases[strings.ToLower(fields[1])] = lease{ip: fields[2], hostname: host}
	}
	if err := sc.Err(); err != nil {
		m.log.Warn("reading dnsmasq leases failed; IP/hostname enrichment skipped", "err", err)
	}
	return leases
}
