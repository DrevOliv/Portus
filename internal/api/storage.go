package api

import (
	"context"
	"net/http"
	"time"

	"portus/internal/storage"
)

// handleDrives: GET /api/sync/drives — attached drives and where they're mounted.
func (s *Server) handleDrives() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		drives, err := s.storage.Drives(ctx)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, drives)
	}
}

// mountRequest is the body of the mount/unmount endpoints.
type mountRequest struct {
	Device string `json:"device"` // e.g. "/dev/sda1"
}

// handleMountDrive: POST /api/sync/drives/mount
func (s *Server) handleMountDrive() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req mountRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		mountpoint, err := s.storage.Mount(ctx, req.Device)
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"mountpoint": mountpoint})
	}
}

// handleUnmountDrive: POST /api/sync/drives/unmount
func (s *Server) handleUnmountDrive() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req mountRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		if err := s.storage.Unmount(ctx, req.Device); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "unmounted"})
	}
}

// handleBrowse: GET /api/sync/browse?path=/mnt — browse a local folder (to pick
// a backup source). Defaults to the filesystem root.
func (s *Server) handleBrowse() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		listing, err := s.storage.Browse(r.URL.Query().Get("path"))
		if err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, listing)
	}
}

// handleBrowseRemote: GET /api/sync/browse/remote?path=/backups — browse a folder
// on the configured destination server (to pick where a backup lands).
func (s *Server) handleBrowseRemote() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		listing, err := s.storage.RemoteBrowse(ctx, s.remoteServer(), r.URL.Query().Get("path"))
		if err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, listing)
	}
}

// remoteMkdirRequest is the body of the remote mkdir endpoint.
type remoteMkdirRequest struct {
	Path string `json:"path"`
}

// handleRemoteMkdir: POST /api/sync/browse/remote/mkdir — create a new folder on
// the destination server.
func (s *Server) handleRemoteMkdir() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req remoteMkdirRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		if err := s.storage.RemoteMkdir(ctx, s.remoteServer(), req.Path); err != nil {
			respondError(w, http.StatusBadGateway, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"path": req.Path})
	}
}

// remoteServer reads the destination server from the persistent rsync settings.
func (s *Server) remoteServer() storage.Server {
	srv := s.cfg.Get().Rsync.Server
	return storage.Server{Host: srv.Host, User: srv.User, Port: srv.Port}
}
