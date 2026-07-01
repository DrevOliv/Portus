// Command dev runs the full HTTP server on your development machine, backed by
// a fake runner instead of real system tools. Nothing touches the OS: nmcli,
// iw, etc. are simulated with canned output, so you can curl every endpoint on
// a Mac exactly as the SPA will.
//
// Run it with:
//
//	go run ./cmd/dev
//
// The config is stored in a temp file (path printed at startup). Delete that
// file to reset the device back to the first-boot setup wizard.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"portable-router/internal/api"
	"portable-router/internal/config"
	"portable-router/internal/sysops"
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

	// The whole point: build the real server, but inject a fake runner.
	// Everything downstream (routing, handlers, parsing) is the production code.
	srv := api.New(log, devRunner{}, store)

	addr := ":8080"
	log.Info("dev server (fake system) listening", "addr", addr)
	log.Info("try: curl -s localhost:8080/api/setup/status | jq")

	if err := http.ListenAndServe(addr, srv); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// devRunner is a sysops.Runner that fakes system commands with realistic
// output, so the server behaves like it's on a Pi with a built-in radio (wlan0,
// AP-capable) and a USB dongle (wlan1, managed-only).
type devRunner struct{}

func (devRunner) Run(_ context.Context, name string, args ...string) sysops.Result {
	joined := strings.Join(args, " ")

	switch {
	case name == "iw" && joined == "dev":
		return okOut(iwDevOutput)
	case name == "iw" && strings.HasPrefix(joined, "phy phy0"):
		return okOut(iwPhy0Info) // built-in radio: AP-capable
	case name == "iw" && strings.HasPrefix(joined, "phy phy1"):
		return okOut(iwPhy1Info) // dongle: managed only

	case name == "nmcli" && strings.Contains(joined, "wifi list"):
		return okOut(
			"HomeNet:88:WPA2\n" +
				"HomeNet:61:WPA2\n" + // same SSID, weaker AP -> deduped
				"Cafe\\:Free:54:\n" + // escaped ':' in name, open network
				"Neighbour:37:WPA3\n",
		)
	case name == "nmcli" && strings.Contains(joined, "wifi connect"):
		return okOut("Device successfully activated\n")

	default:
		return okOut("")
	}
}

func okOut(stdout string) sysops.Result {
	return sysops.Result{Success: true, Stdout: stdout}
}

const iwDevOutput = `phy#1
	Interface wlan1
		ifindex 4
		type managed
phy#0
	Interface wlan0
		ifindex 3
		type managed
`

const iwPhy0Info = `Wiphy phy0
	Supported interface modes:
		 * IBSS
		 * managed
		 * AP
		 * AP/VLAN
		 * monitor
`

const iwPhy1Info = `Wiphy phy1
	Supported interface modes:
		 * managed
		 * monitor
`
