# Portus

A single static Go daemon that turns a Raspberry Pi into a travel router: it
owns all system state (Wi-Fi AP, upstream connection, NAT, drives) and serves
its own HTTP API + UI. Shipped as a flashable Pi image so a fresh Pi is
"flash and go."

## Requirements

- [Go](https://go.dev/dl/) 1.26+ — to build the daemon.
- [Node.js](https://nodejs.org/) 20+ and npm — to build the web UI (the compiled
  daemon has no Node dependency at runtime) and to run the frontend mock.
- A Raspberry Pi to *run* the daemon. The backend only does anything meaningful
  on a Pi (real NetworkManager, hostapd, rsync, tailscale), so that's where it's
  tested; the UI is developed on your laptop against a mock (see below).

## How it's tested

The daemon talks to the OS only through a `sysops.Runner` interface, but its real
value — configuring Wi-Fi, NAT, drives, backups — only exists on the Pi. So:

- **Frontend / UI** is developed against a **mock API** (`web/mock/server.mjs`):
  a tiny Node server that returns canned, type-correct JSON for every endpoint,
  with a control panel to force errors and switch app phases. No Pi, no Go. See
  [`web/README.md`](web/README.md).
- **Backend / API** is checked with an **endpoint smoke test**
  (`scripts/pi-smoke-test.sh`) that runs **on the Pi** against the live daemon,
  hitting the real system. Run it with `make smoke` (copies it over and runs it).

## Project layout

```
cmd/portus/            the daemon — runs on the Pi, uses real system commands
internal/api/          HTTP server: chi router, handlers, JSON responses
internal/config/       desired-state config document + atomic store
internal/sysops/       command runner (real Exec) behind the Runner interface
internal/wifi/         Wi-Fi domain logic (scan, connect)
web/                   single-page UI (React + Vite), embedded into the binary
web/mock/              zero-dep Node mock API for UI development
scripts/               pi-smoke-test.sh — on-Pi API endpoint test
```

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

For live-reload frontend development, run the mock API and the Vite dev server
together — Vite proxies `/api` to the mock:

```bash
make mock      # terminal 1: mock API on :8080 (control panel at /__mock)
make ui-dev    # terminal 2: UI with hot reload on :5173
```

Full details (scripts, structure, how the embed works) are in
[`web/README.md`](web/README.md). Note: until you run `make ui` at least once,
the daemon serves a "web UI not built" hint at `/` — the API still works.

## Running the daemon

On the Pi (or any Linux host with the system tools installed), the daemon uses
the real command runner and actually mutates system state:

```bash
go run ./cmd/portus
```

Normally you don't run it by hand — `make deploy` builds the arm64 binary,
copies it to the Pi, and restarts the `portus` service.

## Testing the API on the Pi

Once the daemon is running on the Pi, smoke-test every endpoint against the live
system:

```bash
make smoke                      # copies scripts/pi-smoke-test.sh to the Pi and runs it (PI=user@host)
# or, on the Pi itself:
./pi-smoke-test.sh              # prompts for the admin password
```

It asserts the status code of every read endpoint plus the safe writes, and
skips destructive ones (shutdown, AP stop, real backups) — those are listed at
the end as manual checks.

## First-boot setup

On a freshly flashed device `setup_complete` is false. Until the setup wizard
finishes, the API is **gated**: only `/api/health`, `/api/wifi/interfaces`, and
`/api/setup/*` are reachable; everything else returns `403`. The wizard detects
the wireless interfaces, pre-fills default role assignments, and — once
submitted — stores the admin password, AP settings, and interface roles, then
flips `setup_complete` true.

When developing the UI, toggle **Setup complete** off in the mock control panel
(http://localhost:8080/__mock) to return to the wizard.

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
