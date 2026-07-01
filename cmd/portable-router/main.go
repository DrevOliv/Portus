// Command portable-router is the production daemon. It runs on the Raspberry Pi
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

	"portable-router/internal/api"
	"portable-router/internal/apnet"
	"portable-router/internal/config"
	"portable-router/internal/sysops"
	"portable-router/internal/system"
	"portable-router/internal/tailscale"
	"portable-router/internal/wifi"
)

const (
	defaultDataPath  = "/var/lib/portable-router/data.json"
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
	dataPath := os.Getenv("PORTABLE_ROUTER_DATA_FILE_PATH")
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

	adminUser := os.Getenv("PORTABLE_ROUTER_ADMIN_USER")
	if adminUser == "" {
		adminUser = defaultAdminUser
	}
	sys := system.New(sysops.Exec{}, adminUser, log)

	ts := tailscale.NewLocalClient(os.Getenv("PORTABLE_ROUTER_TAILSCALE_SOCKET"))

	srv := api.New(log, store, wifiBackend, ap, sys, ts)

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
