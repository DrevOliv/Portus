package apnet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"portus/internal/config"
	"portus/internal/sysops"
)

// hostapdUnit is the systemd unit that runs hostapd. We ship our own
// (portus-hostapd.service, ExecStart=hostapd /etc/hostapd/hostapd.conf)
// rather than Debian's stock hostapd.service, which is masked by default and
// only reads its config through the /etc/default/hostapd DAEMON_CONF indirection.
// Owning the unit ties hostapd directly to the config we render.
const hostapdUnit = "portus-hostapd"

// NMController is the slice of NetworkManager the AP manager needs: toggling
// whether NM manages an interface. The wifi.Backend (D-Bus) satisfies it, so the
// managed/unmanaged switch goes through the same D-Bus path as the rest of NM —
// no shelling out to nmcli.
type NMController interface {
	SetManaged(ctx context.Context, iface string, managed bool) error
}

// Manager brings the access point up from the desired-state config. It renders
// the service config files and converges hostapd/dnsmasq via the Runner.
type Manager struct {
	run   sysops.Runner
	nm    NMController
	log   *slog.Logger
	paths Paths
}

// NewManager builds a Manager. Production passes sysops.Exec{} + the real NM
// backend + DefaultPaths(); dev/tests pass fakes + PathsUnder(tempdir).
func NewManager(run sysops.Runner, nm NMController, paths Paths, log *slog.Logger) *Manager {
	return &Manager{run: run, nm: nm, log: log, paths: paths}
}

// ApplyAP reconciles the access point to match w. It is idempotent — safe to
// re-run on every boot or config change. Sequence:
//
//  1. mark the AP interface unmanaged so NetworkManager stops fighting hostapd
//  2. give the interface a static IP (NM no longer does)
//  3. render + (re)start hostapd, rolling back the config if it won't come up
//  4. render + (re)start dnsmasq to serve DHCP
//  5. install the NAT ruleset so those clients can reach the internet
func (m *Manager) ApplyAP(ctx context.Context, w config.Wifi) error {
	if w.ApIface == "" {
		return errors.New("no AP interface configured")
	}

	// 1. Release the interface from NetworkManager. The unmanaged.conf file makes
	// it persist across NM restarts; the D-Bus call takes effect immediately.
	if err := writeFile(m.paths.NMUnmanaged, renderUnmanaged(w.ApIface)); err != nil {
		return fmt.Errorf("writing unmanaged.conf: %w", err)
	}
	if err := m.nm.SetManaged(ctx, w.ApIface, false); err != nil {
		m.log.Warn("setting AP interface unmanaged failed (continuing)", "err", err)
	}

	// 2. Static IP on the AP interface. `ip addr replace` is idempotent.
	m.run.Run(ctx, "ip", "addr", "replace", apGatewayCIDR, "dev", w.ApIface)
	m.run.Run(ctx, "ip", "link", "set", w.ApIface, "up")

	// 3. hostapd, with rollback: keep the old config so we can restore it if the
	// new one won't start (bad channel/country/etc.).
	oldHostapd, hadOld := readFile(m.paths.HostapdConf)
	if err := writeFile(m.paths.HostapdConf, renderHostapd(w)); err != nil {
		return fmt.Errorf("writing hostapd.conf: %w", err)
	}
	if err := m.restartAndVerify(ctx, hostapdUnit); err != nil {
		if hadOld {
			m.log.Warn("hostapd failed to start; rolling back config", "err", err)
			_ = writeFile(m.paths.HostapdConf, oldHostapd)
			_ = m.restartAndVerify(ctx, hostapdUnit)
		}
		return fmt.Errorf("hostapd did not come up: %w", err)
	}

	// 4. dnsmasq for DHCP.
	if err := writeFile(m.paths.DnsmasqConf, renderDnsmasq(w.ApIface)); err != nil {
		return fmt.Errorf("writing dnsmasq config: %w", err)
	}
	if err := m.restartAndVerify(ctx, "dnsmasq"); err != nil {
		return fmt.Errorf("dnsmasq did not come up: %w", err)
	}

	// 5. NAT, so the clients dnsmasq just addressed can actually get out.
	if err := m.ApplyFirewall(ctx); err != nil {
		return err
	}

	m.log.Info("access point applied", "iface", w.ApIface, "ssid", w.ApSSID)
	return nil
}

// ApplyFirewall installs the nftables ruleset that NATs AP-client traffic out of
// whichever interface currently holds the default route.
//
// Idempotent, and safe to call on every boot: `nft -f` swaps the whole table in
// a single transaction. An invalid ruleset is rejected wholesale and the kernel
// keeps its previous rules, which is why — unlike hostapd — there is nothing to
// roll back here.
//
// The rules live in the kernel, not on disk: nothing persists them across a
// reboot, and nothing needs to. Reconcile re-runs ApplyAP at boot, which is the
// same lifecycle hostapd and dnsmasq already have — the daemon owns this state.
func (m *Manager) ApplyFirewall(ctx context.Context) error {
	if res := m.run.RunInput(ctx, renderNftables(), "nft", "-f", "-"); !res.Success {
		return fmt.Errorf("loading nftables ruleset: %s", firstLine(res.Stderr))
	}
	m.log.Info("firewall applied", "subnet", apSubnetCIDR)
	return nil
}

// Reconcile applies the desired state at boot: if setup is complete, it brings
// the access point up from the stored config, so a reboot restores the AP with
// no user action. A no-op before setup. Safe to call anytime.
func (m *Manager) Reconcile(ctx context.Context, cfg config.Config) error {
	if !cfg.SetupComplete {
		m.log.Info("setup not complete; skipping AP reconcile")
		return nil
	}
	return m.ApplyAP(ctx, cfg.Wifi)
}

// ReleaseAP undoes ApplyAP's interface changes for iface, for when an interface
// stops being the AP. It flushes the static AP address we added (otherwise it
// lingers after NM takes over) and hands the interface back to NetworkManager so
// NM can reuse it — e.g. as an upstream client.
func (m *Manager) ReleaseAP(ctx context.Context, iface string) error {
	if iface == "" {
		return nil
	}
	// Drop the AP's static IP; NM won't necessarily flush a manually-added
	// address unless it activates a connection on the device.
	m.run.Run(ctx, "ip", "addr", "flush", "dev", iface)

	if err := m.nm.SetManaged(ctx, iface, true); err != nil {
		return fmt.Errorf("returning %s to NetworkManager: %w", iface, err)
	}
	return nil
}

// StopAP takes the access point down. It's idempotent: if hostapd isn't running
// (never came up, already stopped, or the unit isn't even loaded), that's the
// desired end state, so we treat it as success rather than erroring.
//
// The nftables table is left installed: with no clients on the AP subnet it can
// match nothing, and leaving it means a later start needn't race to reinstall it.
func (m *Manager) StopAP(ctx context.Context) error {
	if !m.Running(ctx) {
		m.log.Info("StopAP: hostapd already inactive; nothing to do")
		m.run.Run(ctx, "systemctl", "stop", "dnsmasq") // best-effort, in case it lingers
		return nil
	}
	if res := m.run.Run(ctx, "systemctl", "stop", hostapdUnit); !res.Success {
		return fmt.Errorf("stopping hostapd: %s", firstLine(res.Stderr))
	}
	m.run.Run(ctx, "systemctl", "stop", "dnsmasq")
	return nil
}

// Running reports whether the access point is actually up, by checking that
// hostapd is active. This is the source of truth for the UI's AP status — the
// stored config says what the AP *should* be, not whether it's live.
func (m *Manager) Running(ctx context.Context) bool {
	return m.run.Run(ctx, "systemctl", "is-active", hostapdUnit).Success
}

// restartAndVerify restarts a service and confirms it actually became active,
// so a config that parses but crashes on start is still treated as a failure.
func (m *Manager) restartAndVerify(ctx context.Context, service string) error {
	if res := m.run.Run(ctx, "systemctl", "restart", service); !res.Success {
		return fmt.Errorf("restart %s: %s", service, firstLine(res.Stderr))
	}
	if res := m.run.Run(ctx, "systemctl", "is-active", service); !res.Success {
		return fmt.Errorf("%s is not active after restart", service)
	}
	return nil
}

// writeFile writes content to path, creating parent directories as needed.
func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// readFile returns a file's contents and whether it existed.
func readFile(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// firstLine returns the first non-empty, trimmed line of s (for concise errors).
func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return "unknown error"
}
