# Potable Router

A single static Go daemon that turns a Raspberry Pi into a travel router: it
owns all system state (Wi-Fi AP, upstream connection, NAT, drives) and serves
its own HTTP API + UI. Shipped as a flashable Pi image so a fresh Pi is
"flash and go."

## Requirements

- [Go](https://go.dev/dl/) 1.26+
- [Node.js](https://nodejs.org/) 20+ and npm — only to *build* the web UI; the
  compiled daemon has no Node dependency at runtime.
- A Raspberry Pi only for *running* the daemon — you can build and test the
  whole thing on your Mac/PC (see below).

## Two binaries: dev vs prod

There are two entrypoints that share the **exact same server code**. The only
difference is which command runner gets injected:

| Binary | Command | Use | Runner | Touches the system? |
|--------|---------|-----|--------|---------------------|
| **dev**  | `go run ./cmd/dev`             | development & testing on your laptop | fake (canned output) | No |
| **prod** | `go run ./cmd/portable-router` | the real daemon on the Raspberry Pi  | real (`nmcli`, `iw`, …) | Yes |

Because the server talks to the OS only through a `sysops.Runner` interface,
`cmd/dev` swaps in a fake and the whole app runs anywhere; `cmd/portable-router`
swaps in the real one and actually configures the Pi. You develop against `dev`,
then deploy `prod`.

## Project layout

```
cmd/portable-router/   PROD daemon — runs on the Pi, uses real system commands
cmd/dev/               DEV server — runs anywhere, fakes system commands
internal/api/          HTTP server: chi router, handlers, JSON responses
internal/config/       desired-state config document + atomic store
internal/sysops/       command runner (real Exec + FakeRunner for tests)
internal/wifi/         Wi-Fi domain logic (scan, connect)
web/                   single-page UI (React + Vite), embedded into the binary
```

## Running the dev server (no Raspberry Pi needed)

The daemon talks to the system only through a `sysops.Runner` interface. `cmd/dev`
injects a **fake** runner that returns canned output, so the *entire* server —
routing, handlers, parsing — runs on your laptop without root, `nmcli`, or any
hardware.

```bash
go run ./cmd/dev
```

This starts the server on `http://localhost:8080`. In another terminal:

```bash
# health check
curl -s localhost:8080/api/health

# scan for Wi-Fi networks (fake list)
curl -s localhost:8080/api/wifi/scan | jq

# connect to a network
curl -s -X POST localhost:8080/api/wifi/connect \
     -d '{"ssid":"HomeNet","password":"secret","iface":"wlan0"}'
```

Press `Ctrl-C` to stop it.

To simulate new commands, add a case to `devRunner.Run` in `cmd/dev/main.go`.

## Web UI

The daemon serves a single-page app (React + TypeScript + Vite + Tailwind,
animated with motion) that covers first-boot setup, login, and the dashboard
(internet, hotspot, Tailscale, sync, settings). It's compiled into `web/dist/`
and **embedded into the Go binary** via `go:embed`, so there's nothing extra to
deploy on the Pi.

```bash
make ui        # build the SPA into web/dist (this is what the binary embeds)
make build     # builds the UI first, then the arm64 Pi binary
```

For live-reload frontend development, run the dev API and the Vite dev server
together — Vite proxies `/api` to the daemon:

```bash
make run-dev   # terminal 1: API on :8080
make ui-dev    # terminal 2: UI with hot reload on :5173
```

Full details (scripts, structure, how the embed works) are in
[`web/README.md`](web/README.md). Note: until you run `make ui` at least once,
the daemon serves a "web UI not built" hint at `/` — the API still works.

## Running the real (prod) daemon

On the Pi (or any Linux host with the system tools installed), the production
binary uses the real command runner and actually mutates system state:

```bash
go run ./cmd/portable-router
```

## Tests

```bash
go test ./...
```

Tests use the `FakeRunner`, so they need no hardware. Parser tests
(e.g. Wi-Fi scan output) run against captured sample output.

## First-boot setup

On a freshly flashed device `setup_complete` is false. Until the setup wizard
finishes, the API is **gated**: only `/api/health`, `/api/wifi/interfaces`, and
`/api/setup/*` are reachable; everything else returns `403`. The wizard detects
the wireless interfaces, pre-fills default role assignments, and — once
submitted — stores the admin password, AP settings, and interface roles, then
flips `setup_complete` true.

In dev, delete the config file printed at startup to return to the wizard.

## API endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET  | `/api/health`          | liveness check |
| GET  | `/api/status`          | authenticated dashboard snapshot: AP + upstream config, detected interfaces |
| GET  | `/api/setup/status`    | wizard state: `setup_complete`, detected interfaces, default roles |
| POST | `/api/setup/`          | finish setup `{admin_password, ap_ssid, ap_password, ap_iface, upstream_iface, country, upstream_ssid?, upstream_password?}` |
| GET  | `/api/wifi/interfaces` | list wireless interfaces + AP capability |
| GET  | `/api/wifi/scan`       | scan on the configured upstream interface |
| POST | `/api/wifi/connect`    | join a network `{ssid, password}` (uses configured upstream interface) |
| POST | `/api/wifi/ap/start`   | (re)apply the access point from config — renders hostapd/dnsmasq, restarts services |
| POST | `/api/wifi/ap/stop`    | stop the access point |

More endpoints (tailscale, drives, rsync, settings, auth/login) are being added
incrementally.
