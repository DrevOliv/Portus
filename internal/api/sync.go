package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"portus/internal/config"
	"portus/internal/jobs"
)

// --- rsync settings (persistent, in the config) ---

// handleSyncSettings: GET /api/sync/settings. Returns the saved rsync settings,
// filling in the built-in default flags when none are configured so the UI
// always shows the flags that will actually be used.
func (s *Server) handleSyncSettings() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rs := s.cfg.Get().Rsync
		if len(rs.Flags) == 0 {
			rs.Flags = jobs.DefaultFlags
		}
		respondJSON(w, http.StatusOK, rs)
	}
}

// handleSyncSetSettings: PUT /api/sync/settings. Validates the flags, then
// persists the whole rsync settings block to the config document.
func (s *Server) handleSyncSetSettings() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req config.Rsync
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := jobs.ValidateFlags(req.Flags); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		saved, err := s.cfg.Update(func(c *config.Config) { c.Rsync = req })
		if err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, saved.Rsync)
	}
}

// --- jobs (ephemeral, in the manager) ---

// handleSyncListJobs: GET /api/sync/jobs
func (s *Server) handleSyncListJobs() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, s.jobs.List())
	}
}

// createJobRequest is the body of POST /api/sync/jobs.
type createJobRequest struct {
	Name     string `json:"name"`
	Source   string `json:"source"`
	DestPath string `json:"dest_path"`
}

// handleSyncCreateJob: POST /api/sync/jobs. Creating a job also starts it (it
// queues behind any running job).
func (s *Server) handleSyncCreateJob() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createJobRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		job, err := s.jobs.Create(jobs.CreateInput{
			Name:     req.Name,
			Source:   req.Source,
			DestPath: req.DestPath,
		})
		if err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		respondJSON(w, http.StatusCreated, job)
	}
}

// handleSyncGetJob: GET /api/sync/jobs/{id} — the current snapshot, polled for
// live progress.
func (s *Server) handleSyncGetJob() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		job, ok := s.jobs.Get(chi.URLParam(r, "id"))
		if !ok {
			respondError(w, http.StatusNotFound, jobs.ErrNotFound.Error())
			return
		}
		respondJSON(w, http.StatusOK, job)
	}
}

// handleSyncRemoveJob: DELETE /api/sync/jobs/{id}
func (s *Server) handleSyncRemoveJob() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.jobs.Remove(chi.URLParam(r, "id")); err != nil {
			respondJobError(w, err)
			return
		}
		respondJSON(w, http.StatusNoContent, nil)
	}
}

// handleSyncCancelJob: POST /api/sync/jobs/{id}/cancel
func (s *Server) handleSyncCancelJob() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.jobs.Cancel(chi.URLParam(r, "id")); err != nil {
			respondJobError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "cancelling"})
	}
}

// handleSyncRetryJob: POST /api/sync/jobs/{id}/retry
func (s *Server) handleSyncRetryJob() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		job, err := s.jobs.Retry(chi.URLParam(r, "id"))
		if err != nil {
			respondJobError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, job)
	}
}

// respondJobError maps a manager error to the right HTTP status: unknown id is
// 404, an operation blocked by the job's state is 409, anything else 400.
func respondJobError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		respondError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, jobs.ErrActive), errors.Is(err, jobs.ErrNotActive):
		respondError(w, http.StatusConflict, err.Error())
	default:
		respondError(w, http.StatusBadRequest, err.Error())
	}
}
