package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

// respondJSON writes v as a JSON body with the given HTTP status code.
// Success and failure are communicated by the status code, not by a field
// in the body: 2xx means it worked, 4xx/5xx means it didn't.
//
// Pass nil for v (with status 204) when there's nothing to return.
func respondJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Status and (partial) body are already sent, so we can only log.
		slog.Error("encoding response body failed", "err", err)
	}
}

// errorResponse is the single shape every failure returns, so the client
// can always read err.error the same way regardless of endpoint.
type errorResponse struct {
	Error string `json:"error"`
}

// respondError writes a consistent {"error": "..."} body with a failure status.
func respondError(w http.ResponseWriter, status int, msg string) {
	respondJSON(w, status, errorResponse{Error: msg})
}

// decodeJSON reads and validates a JSON request body into dst.
// It rejects unknown fields and trailing garbage so malformed requests
// fail loudly with a 400 instead of silently ignoring typos.
//
// Returns an error suitable for passing straight to respondError with 400.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return err
	}
	// A valid body is exactly one JSON value; anything after it is a mistake.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("body must contain a single JSON object")
	}
	return nil
}
