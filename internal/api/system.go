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
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		if err := s.system.Shutdown(ctx); err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "shutting down"})
	}
}
