package api

import (
	"context"
	"net/http"
	"strings"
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

// testServerRequest optionally carries a server to test. When host/user are
// empty the handler falls back to the saved settings, so the button works both
// for the values currently in the form and for the persisted config.
type testServerRequest struct {
	Host string `json:"host"`
	User string `json:"user"`
	Port int    `json:"port"`
}

// handleTestServer: POST /api/sync/test — check the destination server is
// reachable over SSH. Reachability is reported in the 200 body (not as an HTTP
// error), so the UI can render a red/green result without special-casing.
func (s *Server) handleTestServer() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req testServerRequest
		if err := decodeJSON(r, &req); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		server := storage.Server{Host: strings.TrimSpace(req.Host), User: strings.TrimSpace(req.User), Port: req.Port}
		if server.Host == "" && server.User == "" {
			server = s.remoteServer() // no override sent → test what's saved
		}

		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		if err := s.storage.TestServer(ctx, server); err != nil {
			respondJSON(w, http.StatusOK, map[string]any{"reachable": false, "detail": err.Error()})
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{"reachable": true})
	}
}

// handleServerKey: GET /api/sync/key — the daemon's public SSH key, to authorize
// on the backup server. Generated on first request if it doesn't exist yet.
func (s *Server) handleServerKey() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		if err := s.sshKeys.Ensure(ctx); err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		pub, err := s.sshKeys.PublicKey()
		if err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"public_key": pub})
	}
}

// remoteServer reads the destination server from the persistent rsync settings.
func (s *Server) remoteServer() storage.Server {
	srv := s.cfg.Get().Rsync.Server
	return storage.Server{Host: srv.Host, User: srv.User, Port: srv.Port}
}
