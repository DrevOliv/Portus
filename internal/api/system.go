package api

import (
	"context"
	"net/http"
	"time"
)

// handleShutdown: POST /api/system/shutdown — powers the device off. Requires a
// session (it's behind the auth gate). The response is sent before the machine
// actually goes down, so the SPA can show a "shutting down" screen.
func (s *Server) handleShutdown() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()

		// Flush any drives mounted under the managed base before powering off, so
		// the Pi never goes down with a drive still mounted (which risks a dirty
		// filesystem when it's unplugged). Best-effort — log and continue.
		if err := s.storage.UnmountAll(ctx); err != nil {
			s.log.Warn("unmounting drives before shutdown failed", "err", err)
		}

		if err := s.system.Shutdown(ctx); err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "shutting down"})
	}
}
