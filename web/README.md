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

Run the Go dev daemon and the Vite dev server side by side. Vite serves the UI
on `:5173` with hot-module reload and **proxies `/api` to the daemon on `:8080`**
(configured in `vite.config.ts`), so the SPA talks to the real API without CORS:

```bash
# terminal 1 — the API (fake system backend, no Pi needed)
make run-dev            # go run ./cmd/dev, listens on :8080

# terminal 2 — the UI with hot reload
make ui-dev             # cd web && npm run dev, open http://localhost:5173
```

Edit anything under `web/src/` and the browser updates instantly. To re-run the
first-boot wizard, delete the dev config file printed when `cmd/dev` starts.

> Serving the UI from `:8080` (embedded) vs `:5173` (Vite): use `:5173` while
> developing for hot reload; run `make ui` and hit `:8080` to test the exact
> bundle that ships in the binary.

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
