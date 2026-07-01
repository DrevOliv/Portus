package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// Serve runs handler on addr until ctx is cancelled, then gracefully drains
// in-flight requests. It owns only the HTTP mechanics — the caller (main) owns
// the wiring and lifecycle (signals, config, reconcile) and passes in a
// signal-aware ctx.
func Serve(ctx context.Context, log *slog.Logger, addr string, handler http.Handler) error {
	httpServer := &http.Server{Addr: addr, Handler: handler}

	// ListenAndServe blocks, so run it in a goroutine and report a fatal error back.
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutdown signal received, draining connections")
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutCtx)
}
