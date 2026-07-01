// Package wifi manages the upstream Wi-Fi connection via nmcli: scanning for
// networks and connecting to one. It talks to the system only through a
// sysops.Runner, so it can be built and tested on any machine.
package wifi

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"portable-router/internal/sysops"
)

// Network is a single Wi-Fi network found during a scan.
type Network struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal"`   // 0-100
	Security string `json:"security"` // e.g. "WPA2", or "Open"
}

// Service runs Wi-Fi operations. Construct it with New.
type Service struct {
	run sysops.Runner
	log *slog.Logger
}

// New builds a Service backed by the given runner. Pass sysops.Exec{} in
// production, or a *sysops.FakeRunner in tests.
func New(run sysops.Runner, log *slog.Logger) *Service {
	return &Service{run: run, log: log}
}

// Scan lists the Wi-Fi networks visible on iface, strongest signal first.
// It triggers a fresh scan (--rescan yes) rather than returning cached results.
func (s *Service) Scan(ctx context.Context, iface string) ([]Network, error) {
	// -t = terse, colon-separated, machine-readable output.
	// -f = only these fields, in this order.
	res := s.run.Run(ctx, "nmcli",
		"-t", "-f", "SSID,SIGNAL,SECURITY",
		"device", "wifi", "list", "ifname", iface, "--rescan", "yes",
	)
	if !res.Success {
		return nil, fmt.Errorf("wifi scan failed: %s", firstLine(res.Stderr))
	}
	return parseScan(res.Stdout), nil
}

// Connect associates iface with the given SSID. Leave password empty for an
// open network.
func (s *Service) Connect(ctx context.Context, ssid, password, iface string) error {
	args := []string{"device", "wifi", "connect", ssid, "ifname", iface}
	if password != "" {
		args = append(args, "password", password)
	}

	res := s.run.Run(ctx, "nmcli", args...)
	if !res.Success {
		return fmt.Errorf("wifi connect to %q failed: %s", ssid, firstLine(res.Stderr))
	}
	return nil
}

// parseScan turns nmcli's terse output into a deduplicated, sorted list.
// nmcli lists one row per access point, so the same SSID can appear several
// times; we keep the strongest reading of each.
func parseScan(out string) []Network {
	seen := make(map[string]Network)

	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := splitNmcliRow(line)
		if len(fields) < 3 {
			continue
		}

		ssid := fields[0]
		if ssid == "" {
			continue // hidden network, nothing useful to show
		}
		signal, _ := strconv.Atoi(fields[1]) // non-numeric -> 0, acceptable
		security := fields[2]
		if security == "" {
			security = "Open"
		}

		if existing, ok := seen[ssid]; !ok || signal > existing.Signal {
			seen[ssid] = Network{SSID: ssid, Signal: signal, Security: security}
		}
	}

	networks := make([]Network, 0, len(seen))
	for _, n := range seen {
		networks = append(networks, n)
	}
	sort.Slice(networks, func(i, j int) bool {
		return networks[i].Signal > networks[j].Signal
	})
	return networks
}

// splitNmcliRow splits one terse nmcli row on ':' while respecting nmcli's
// backslash escaping: a literal colon inside a field is written "\:" and a
// literal backslash as "\\". Without this an SSID containing ':' would be torn
// into the wrong number of fields.
func splitNmcliRow(row string) []string {
	var fields []string
	var b strings.Builder
	escaped := false

	for _, r := range row {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == ':':
			fields = append(fields, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	fields = append(fields, b.String())
	return fields
}

// firstLine returns the first non-empty line of s, trimmed. nmcli errors are
// often multi-line; the first line is the useful summary.
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return "unknown error"
}
