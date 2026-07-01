// Command dev runs the full HTTP server on your development machine, backed by
// fakes instead of the real system (fake NetworkManager, a runner that writes
// rendered configs to a temp dir). It has the same shape as the production
// composition root in cmd/portable-router — only the dependencies differ.
//
// Run it with:
//
//	go run ./cmd/dev
//
// Config + rendered files go under $TMPDIR; delete them to reset to first-boot.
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

	"portable-router/internal/api"
	"portable-router/internal/apnet"
	"portable-router/internal/config"
	"portable-router/internal/sysops"
	"portable-router/internal/system"
	"portable-router/internal/tailscale"
	"portable-router/internal/wifi"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// --- wiring: build FAKE dependencies ---
	dataPath := filepath.Join(os.TempDir(), "potable-router-dev.json")
	store, err := config.Load(dataPath)
	if err != nil {
		return err
	}
	log.Info("dev config file", "path", dataPath, "hint", "delete to re-run setup")

	fakeWifi := wifi.NewFakeBackend()

	// A runner that "succeeds" at every command, writing rendered configs to a
	// temp dir instead of /etc; same fake NM backend for the managed toggle.
	etcDir := filepath.Join(os.TempDir(), "potable-router-etc")
	fakeRunner := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	ap := apnet.NewManager(fakeRunner, fakeWifi, apnet.PathsUnder(etcDir), log)
	log.Info("dev AP config dir", "path", etcDir)

	sys := system.New(fakeRunner, "admin", log)
	ts := tailscale.NewFakeBackend()
	srv := api.New(log, store, fakeWifi, ap, sys, ts)

	// --- boot reconcile, same as prod ---
	reconcileCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := fakeWifi.EnsureWirelessEnabled(reconcileCtx); err != nil {
		log.Error("enabling wifi failed", "err", err)
	}
	if err := ap.Reconcile(reconcileCtx, store.Get()); err != nil {
		log.Error("dev reconcile failed", "err", err)
	}
	cancel()

	log.Info("dev server (fake NetworkManager) starting")
	log.Info("try: curl -s localhost:8080/api/setup/status | jq")
	return api.Serve(ctx, log, ":8080", srv)
}
