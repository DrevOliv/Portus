// Command dev runs the full HTTP server on your development machine, backed by
// a fake NetworkManager instead of the real D-Bus one. Nothing touches the OS,
// so you can curl every endpoint on a Mac exactly as the SPA will.
//
// Run it with:
//
//	go run ./cmd/dev
//
// The config is stored in a temp file (path printed at startup). Delete that
// file to reset the device back to the first-boot setup wizard.
package main

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"portable-router/internal/api"
	"portable-router/internal/apnet"
	"portable-router/internal/config"
	"portable-router/internal/sysops"
	"portable-router/internal/wifi"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	dataPath := filepath.Join(os.TempDir(), "potable-router-dev.json")
	store, err := config.Load(dataPath)
	if err != nil {
		log.Error("loading config", "err", err)
		os.Exit(1)
	}
	log.Info("dev config file", "path", dataPath, "hint", "delete this file to re-run setup")

	fakeWifi := wifi.NewFakeBackend()

	// Fake AP manager: a runner that "succeeds" at every command, writing the
	// rendered configs to a temp dir instead of /etc, and the same fake NM
	// backend for the managed/unmanaged toggle. So ApplyAP runs its full logic on
	// your Mac without touching the system.
	etcDir := filepath.Join(os.TempDir(), "potable-router-etc")
	fakeRunner := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	ap := apnet.NewManager(fakeRunner, fakeWifi, apnet.PathsUnder(etcDir), log)
	log.Info("dev AP config dir", "path", etcDir)

	// The whole point: build the real server, but inject fakes.
	// Everything downstream (routing, handlers, config) is the production code.
	srv := api.New(log, store, fakeWifi, ap)

	addr := ":8080"
	log.Info("dev server (fake NetworkManager) listening", "addr", addr)
	log.Info("try: curl -s localhost:8080/api/setup/status | jq")

	if err := http.ListenAndServe(addr, srv); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
