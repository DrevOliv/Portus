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
	"syscall"
	"time"

	"portus/internal/api"
	"portus/internal/apnet"
	"portus/internal/config"
	"portus/internal/jobs"
	"portus/internal/storage"
	"portus/internal/sysops"
	"portus/internal/system"
	"portus/internal/tailscale"
	"portus/internal/wifi"
)

const (
	defaultDataPath  = "/var/lib/portus/data.json"
	defaultAdminUser = "admin"
)

func main() {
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

	// Backup job manager: runs rsync jobs one at a time, reading the persistent
	// rsync settings from the config on each run. Bound to ctx so a shutdown
	// stops any running job.
	jobMgr := jobs.NewManager(ctx, sysops.Exec{}, rsyncSettings(store), log)

	// Storage service: lists/mounts drives and browses folders. "" mount base
	// means the default (/mnt).
	storageSvc := storage.New(sysops.Exec{}, "")

	srv := api.New(log, store, wifiBackend, ap, sys, ts, jobMgr, storageSvc)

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
func rsyncSettings(store *config.Store) func() jobs.Settings {
	return func() jobs.Settings {
		rs := store.Get().Rsync
		return jobs.Settings{
			Flags:   rs.Flags,
			BwLimit: rs.BwLimit,
			Server:  jobs.Server{Host: rs.Server.Host, User: rs.Server.User, Port: rs.Server.Port},
		}
	}
}
