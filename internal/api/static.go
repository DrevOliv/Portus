package api

import (
	"io/fs"
	"net/http"
	"strings"

	"portable-router/web"
)

// spaHandler serves the embedded single-page app. Real files (index.html, the
// hashed /assets/* bundles) are served directly with the right content type;
// any other path falls back to index.html so client-side routing works on deep
// links and refreshes. /api is handled by the router before this ever runs.
func (s *Server) spaHandler() http.Handler {
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		// dist is embedded at build time; a failure here is a programming error.
		panic("web: cannot open embedded dist: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(dist))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqPath := strings.TrimPrefix(r.URL.Path, "/")
		if reqPath == "" {
			reqPath = "index.html"
		}

		// If the requested file exists in the bundle, let the file server handle
		// it (it sets Content-Type and handles caching/range requests).
		if f, err := dist.Open(reqPath); err == nil {
			f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}

		// Unknown path: hand back index.html and let the SPA router decide.
		serveIndex(w, dist)
	})
}

// serveIndex writes index.html, or a helpful hint if the UI hasn't been built.
func serveIndex(w http.ResponseWriter, dist fs.FS) {
	data, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		http.Error(w, "web UI not built yet — run `make ui`", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
