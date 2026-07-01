package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"portable-router/internal/apnet"
	"portable-router/internal/config"
	"portable-router/internal/sysops"
	"portable-router/internal/wifi"
)

// defaultDataPath is where the config document lives unless overridden by the
// TRAVELROUTER_DATA_FILE_PATH environment variable.
const defaultDataPath = "/var/lib/portable-router/data.json"

// Run starts the HTTP server and blocks until a shutdown signal (Ctrl-C or
// SIGTERM from systemd) arrives, then gracefully drains in-flight requests.
// It returns an error for main to report and turn into an exit code.
func Run(ctx context.Context) error {
	// ctx is cancelled when we receive SIGINT or SIGTERM.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	dataPath := os.Getenv("TRAVELROUTER_DATA_FILE_PATH")
	if dataPath == "" {
		dataPath = defaultDataPath
	}
	store, err := config.Load(dataPath)
	if err != nil {
		return err
	}

	wifiBackend, err := wifi.NewBackend() // real NetworkManager (D-Bus) on the Pi
	if err != nil {
		return err
	}

	// Real command runner + real NM backend + real /etc paths for the AP reconcile.
	ap := apnet.NewManager(sysops.Exec{}, wifiBackend, apnet.DefaultPaths(), log)

	srv := New(log, store, wifiBackend, ap)

	httpServer := &http.Server{
		Addr:    ":8080",
		Handler: srv, // *Server satisfies http.Handler via ServeHTTP
	}

	// ListenAndServe blocks forever, so run it in a goroutine and report any
	// startup error back over a channel.
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// Wait for either a fatal server error or a shutdown signal.
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutdown signal received, draining connections")
	}

	// Give in-flight requests up to 10s to finish before forcing the close.
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutCtx)
}
