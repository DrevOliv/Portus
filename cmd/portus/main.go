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
	updSvc := updates.New(sysops.Exec{}, log, version, manifestURL)
	go updSvc.RunBackgroundChecks(ctx) // refresh the update badge/banner on a schedule

	srv := api.New(log, store, wifiBackend, ap, sys, ts, jobMgr, storageSvc, sshKeys, updSvc)

	// --- boot reconcile: bring the system to its desired state ---
	reconcileCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	if err := wifiBackend.EnsureWirelessEnabled(reconcileCtx); err != nil {
		log.Error("enabling wifi failed", "err", err) // non-fatal
	}
	if err := ap.Reconcile(reconcileCtx, store.Get()); err != nil {
		log.Error("boot reconcile failed", "err", err) // non-fatal: still serve the UI
	}
	cancel()

	// --- serve until a shutdown signal ---
	return api.Serve(ctx, log, ":8080", srv)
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
