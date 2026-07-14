// Command portus is the production daemon. It runs on the Raspberry Pi
// and uses the real system: NetworkManager over D-Bus, and real commands/files
// for hostapd/dnsmasq. This file is the composition root — it wires the pieces
// together, reconciles at boot, and serves the API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"portus/internal/api"
	"portus/internal/apnet"
	"portus/internal/config"
	"portus/internal/jobs"
	"portus/internal/sshkey"
	"portus/internal/storage"
	"portus/internal/sysops"
	"portus/internal/system"
	"portus/internal/tailscale"
	"portus/internal/updates"
	"portus/internal/wifi"
)

const (
	defaultDataPath  = "/var/lib/portus/data.json"
	defaultAdminUser = "admin"
)

// version is the running build's version, injected at build time via
// -ldflags "-X main.version=…" (see the Makefile/Dockerfile). It's what the app
// self-updater compares against the release manifest.
var version = "dev"

// updateURL is the default release-manifest URL, baked in at build time via
// -ldflags "-X main.updateURL=…". It's a fixed vendor constant so every device
// checks the same server with no per-device config. PORTUS_UPDATE_URL overrides
// it (for dev/testing/self-hosting). Empty = app self-updates are disabled.
var updateURL = "http://192.168.2.1:8080/manifest.json"

func main() {
	// `portus --version` prints the version and exits — used by the self-updater
	// to sanity-check a freshly downloaded binary before installing it.
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version" || os.Args[1] == "version") {
		fmt.Println(version)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	// Signal-aware context: cancelled on Ctrl-C or SIGTERM (systemd stop).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// --- wiring: build the real dependencies ---
	dataPath := os.Getenv("PORTUS_DATA_FILE_PATH")
	if dataPath == "" {
		dataPath = defaultDataPath
	}
	store, err := config.Load(dataPath)
	if err != nil {
		return err
	}

	wifiBackend, err := wifi.NewBackend() // real NetworkManager over D-Bus
	if err != nil {
		return err
	}

	ap := apnet.NewManager(sysops.Exec{}, wifiBackend, apnet.DefaultPaths(), log)

	adminUser := os.Getenv("PORTUS_ADMIN_USER")
	if adminUser == "" {
		adminUser = defaultAdminUser
	}
	sys := system.New(sysops.Exec{}, adminUser, log)

	ts := tailscale.NewLocalClient(os.Getenv("PORTUS_TAILSCALE_SOCKET"))

	// The daemon's SSH identity for reaching the backup server. Lives next to the
	// data file (e.g. /var/lib/portus/.ssh). Generated now if missing so its
	// public key is ready to show the moment the user opens the backup settings.
	sshKeys := sshkey.New(sysops.Exec{}, filepath.Join(filepath.Dir(dataPath), ".ssh"))
	if err := sshKeys.Ensure(ctx); err != nil {
		log.Error("generating backup ssh key failed", "err", err) // non-fatal; retried on demand
	}

	// Backup job manager: runs rsync jobs one at a time, reading the persistent
	// rsync settings from the config on each run. Bound to ctx so a shutdown
	// stops any running job.
	jobMgr := jobs.NewManager(ctx, sysops.Exec{}, rsyncSettings(store, sshKeys), log)

	// Storage service: lists/mounts drives and browses folders. "" mount base
	// means the default (/mnt). The ssh identity authenticates remote browsing.
	storageSvc := storage.New(sysops.Exec{}, "", sshKeys)

	// Updates: system (apt) packages, and the app self-updater. The manifest URL
	// is the baked-in default, overridable via PORTUS_UPDATE_URL. Empty disables
	// app updates.
	manifestURL := os.Getenv("PORTUS_UPDATE_URL")
	if manifestURL == "" {
		manifestURL = updateURL
	}
	// Refreshing the DNS adblock list rides along on the update cadence. The
	// closure no-ops unless adblock is enabled and the list has gone stale (HaGeZi
	// rebuilds daily; a weekly refresh keeps a router current without hammering the
	// mirror), so the background loop can call it every cycle.
	refreshBlocklist := func(ctx context.Context) error {
		cfg := store.Get()
		if !cfg.Adblock.Enabled {
			return nil
		}
		if age, ok := ap.BlocklistAge(); ok && age < 7*24*time.Hour {
			return nil
		}
		return ap.RefreshBlocklist(ctx, cfg.Wifi.ApIface)
	}
	updSvc := updates.New(sysops.Exec{}, log, version, manifestURL, refreshBlocklist)
	go updSvc.RunBackgroundChecks(ctx) // refresh the update badge/banner on a schedule

	srv := api.New(log, store, wifiBackend, ap, sys, ts, jobMgr, storageSvc, sshKeys, updSvc)

	// --- boot reconcile: bring the system to its desired state ---
	reconcileCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	if err := wifiBackend.EnsureWirelessEnabled(reconcileCtx); err != nil {
		log.Error("enabling wifi failed", "err", err) // non-fatal
	}
	// A configured device restores its saved AP; an unconfigured one broadcasts a
	// temporary hotspot so the user can reach the wizard. The two are mutually
	// exclusive on SetupComplete and each self-guards, so both are safe to call.
	if err := ap.Reconcile(reconcileCtx, store.Get()); err != nil {
		log.Error("boot reconcile failed", "err", err) // non-fatal: still serve the UI
	}
	if err := startSetupHotspot(reconcileCtx, ap, wifiBackend, sysops.Exec{}, store, log); err != nil {
		log.Error("starting first-boot setup hotspot failed", "err", err) // non-fatal
	}
	cancel()

	// --- serve until a shutdown signal ---
	return api.Serve(ctx, log, ":8080", srv)
}

// First-boot setup hotspot -------------------------------------------------------

const (
	// setupSSID is the temporary first-boot hotspot's name. Before the device is
	// configured there is no network to reach the wizard on, so the daemon
	// broadcasts this as an *open* network (no password); a phone joins it in one
	// tap and browses to the UI at 192.168.4.1:8080 to run setup — the way
	// consumer routers present their initial config network. It's replaced by the
	// user's own (password-protected) hotspot the moment setup completes.
	setupSSID = "Portus-Setup"

	// fallbackCountry is only used to satisfy hostapd's ieee80211d when the real
	// regulatory domain is unknown. Channel 6 (2.4 GHz) is legal in every domain,
	// so this is safe as a temporary broadcast setting; the user picks their real
	// country in the wizard.
	fallbackCountry = "US"
)

// startSetupHotspot brings up the temporary first-boot access point so the user
// can connect and reach the setup wizard, and records the interface + regulatory
// country it chose so the wizard can pre-fill its Advanced section. It is a no-op
// once setup is complete — the configured AP is handled by ap.Reconcile — so it's
// safe to call unconditionally at boot.
func startSetupHotspot(ctx context.Context, ap *apnet.Manager, nm wifi.Backend, run sysops.Runner, store *config.Store, log *slog.Logger) error {
	if store.Get().SetupComplete {
		return nil
	}

	// Pick the interface to broadcast on: the first AP-capable radio (PickRoles
	// prefers wlan0, the Pi's built-in). Without one there's nothing to run on.
	ifaces, err := nm.Interfaces(ctx)
	if err != nil {
		return fmt.Errorf("listing interfaces for setup hotspot: %w", err)
	}
	apIface, _ := wifi.PickRoles(ifaces)
	if apIface == "" {
		log.Warn("no AP-capable interface; cannot start setup hotspot — reach the wizard over ethernet instead")
		return nil
	}

	// Best-effort regulatory country from the kernel's current domain. Used to
	// pre-fill the wizard and to keep hostapd's ieee80211d happy.
	country := detectCountry(ctx, run)

	// Record what we chose so GET /api/setup/status pre-fills the wizard, and so
	// the upstream scan hides our own AP (handleWifiScan filters Wifi.ApSSID).
	// Only a real detected country is persisted (not the "world"/unknown
	// fallback), and SetupComplete is never flipped — still unconfigured.
	if _, err := store.Update(func(c *config.Config) {
		c.Wifi.ApIface = apIface
		c.Wifi.ApSSID = setupSSID
		if isRealCountry(country) {
			c.Wifi.Country = country
		}
	}); err != nil {
		log.Warn("persisting setup-hotspot defaults failed (continuing)", "err", err)
	}

	regCountry := country
	if !isRealCountry(regCountry) {
		regCountry = fallbackCountry
	}

	log.Info("bringing up first-boot setup hotspot (open)", "iface", apIface, "ssid", setupSSID, "country", regCountry)
	return ap.ApplyAP(ctx, config.Wifi{
		ApIface:    apIface,
		ApSSID:     setupSSID,
		ApPassword: "", // open network — no passphrase for first-boot setup
		Country:    regCountry,
	}, false) // no adblocking on the throwaway setup hotspot
}

// detectCountry reads the kernel's current wireless regulatory domain via
// `iw reg get`. On a fresh Pi this is often "00" (world / unset), which we treat
// as unknown. Best-effort: any error or missing tool yields "".
func detectCountry(ctx context.Context, run sysops.Runner) string {
	res := run.Run(ctx, "iw", "reg", "get")
	if !res.Success {
		return ""
	}
	// Lines look like "country DE: DFS-ETSI" or "country 00: DFS-UNSET".
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "country ") {
			continue
		}
		code := strings.TrimSpace(strings.TrimPrefix(line, "country "))
		if i := strings.IndexByte(code, ':'); i >= 0 {
			code = code[:i]
		}
		return strings.ToUpper(strings.TrimSpace(code))
	}
	return ""
}

// isRealCountry reports whether code is a usable 2-letter regulatory domain —
// not empty and not the "00" world/unset domain.
func isRealCountry(code string) bool {
	return len(code) == 2 && code != "00"
}

// rsyncSettings adapts the persistent config into the jobs package's Settings,
// read fresh on each run so a settings change takes effect without a restart.
// The daemon's SSH identity is injected into every job's transport.
func rsyncSettings(store *config.Store, sshKeys *sshkey.Manager) func() jobs.Settings {
	return func() jobs.Settings {
		rs := store.Get().Rsync
		return jobs.Settings{
			Flags:      rs.Flags,
			BwLimit:    rs.BwLimit,
			Server:     jobs.Server{Host: rs.Server.Host, User: rs.Server.User, Port: rs.Server.Port},
			SSHOptions: sshKeys.SSHOptions(),
		}
	}
}
