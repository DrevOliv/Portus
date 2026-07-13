# Web UI

The single-page app served by the daemon — React + TypeScript + Vite +
Tailwind v4, animated with [motion](https://motion.dev). The production build is
compiled into `web/dist/` and **embedded into the Go binary** via `go:embed`
(see `web/embed.go`), so the daemon ships as one static file with no separate
web root to deploy.

## Requirements

- [Node.js](https://nodejs.org/) 20+ and npm (only for *building* the UI — the
  Go binary itself has no Node dependency at runtime).

## Quick start

From the repo root:

```bash
make ui        # npm install + build → web/dist (what the Go binary embeds)
make build     # builds the UI first, then cross-compiles the Pi binary
```

Or directly, from `web/`:

```bash
npm install
npm run build  # type-checks (tsc -b) then bundles into web/dist
```

## Developing with live reload

The real backend only does anything meaningful on a Pi (NetworkManager, hostapd,
rsync, tailscale), so for UI work we run a **mock API** instead — a small
zero-dependency Node server (`mock/server.mjs`) that answers every `/api/*` route
the SPA calls with canned, type-correct JSON.

Run the mock and the Vite dev server side by side. Vite serves the UI on `:5173`
with hot-module reload and **proxies `/api` to the mock on `:8080`** (configured
in `vite.config.ts`), so the SPA talks to the API without CORS:

```bash
# terminal 1 — the mock API (no Pi, no Go needed)
make mock               # cd web && npm run mock, listens on :8080

# terminal 2 — the UI with hot reload
make ui-dev             # cd web && npm run dev, open http://localhost:5173
```

Edit anything under `web/src/` and the browser updates instantly.

### Toggling errors and app phases

Open the mock's control panel at **http://localhost:8080/__mock**. From there you
can, live (no restart):

- Force any subsystem (wifi, tailscale, sync, updates, …) to return
  `500 {"error": …}` instead of data, to test error states.
- Flip **Authenticated** off (endpoints 401 → the app shows Login) or **Setup
  complete** off (the app shows the first-boot wizard).

A few errors are payload-driven with no toggle needed: log in with password
`wrong`, wifi-connect with password `wrong`, or sync-test with host `bad`.

> The mock's responses mirror `src/lib/types.ts`. If you change an API shape in
> the Go backend, update the types **and** the canned data in `mock/server.mjs`.

## Testing the real API

The mock proves the UI renders every response; it does **not** prove the Go
daemon behaves. For that, run the endpoint smoke test against a real daemon on
the Pi:

```bash
make smoke              # copies scripts/pi-smoke-test.sh to the Pi and runs it (PI=user@host)
```

## Other scripts

```bash
npm run typecheck   # tsc -b --noEmit, no bundle
npm run preview     # serve the built dist/ locally to sanity-check the bundle
```

## How it's wired

- `web/dist/` is git-ignored except for a `.gitkeep`, so `go:embed all:dist`
  always compiles even on a fresh checkout that hasn't built the UI yet. Until
  you run `make ui`, the daemon serves a "web UI not built" hint at `/`.
- Any non-`/api` request is handled by the SPA (see `internal/api/static.go`),
  falling back to `index.html` so client-side routes (deep links, refresh) work.

## Structure

```
web/
  index.html            app entry
  vite.config.ts        build + dev proxy config
  embed.go              go:embed of dist/ (Go side)
  src/
    main.tsx  App.tsx   bootstrap + phase gate (setup / login / app)
    lib/                api client, types, motion presets, helpers
    hooks/              usePolling
    components/         AppShell, SplashLayout, ui/ primitives
    pages/              Overview, Internet, Hotspot, Tailscale, Sync, Settings
      setup/            first-boot wizard
```
