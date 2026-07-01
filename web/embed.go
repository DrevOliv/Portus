// Package web embeds the built single-page app so the daemon ships as one
// static binary — no separate web root to deploy on the Pi.
//
// Dist holds the Vite build output (web/dist). Build it with `make ui` (or
// `npm run build` in web/) before compiling the Go binary; the `all:` prefix
// lets the embed compile even when dist only contains the committed .gitkeep,
// so `go build`/`go test` stay green on a fresh checkout that hasn't built the
// UI yet.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
