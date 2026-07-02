package tailscale

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// DefaultSocket is where tailscaled listens for LocalAPI requests on Linux.
const DefaultSocket = "/var/run/tailscale/tailscaled.sock"

// localAPIHost is the fixed Host header tailscaled's LocalAPI expects (it guards
// against DNS-rebinding since the API is plain HTTP).
const localAPIHost = "local-tailscaled.sock"

// localClient talks to tailscaled over its unix-socket LocalAPI.
type localClient struct {
	socket string
	http   *http.Client
}

// compile-time check that *localClient satisfies Backend.
var _ Backend = (*localClient)(nil)

// NewLocalClient builds a client for the tailscaled socket. Empty socket uses
// DefaultSocket.
func NewLocalClient(socket string) Backend {
	if socket == "" {
		socket = DefaultSocket
	}
	return &localClient{
		socket: socket,
		http: &http.Client{
			Transport: &http.Transport{
				// Ignore the request's host/network and always dial the socket.
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", socket)
				},
			},
		},
	}
}

func (c *localClient) Status(ctx context.Context) (*Status, error) {
	data, err := c.do(ctx, http.MethodGet, "/status", nil)
	if err != nil {
		return nil, err
	}
	var raw rawStatus
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing tailscale status: %w", err)
	}
	st := raw.toStatus()

	// Accept-routes lives in prefs, not status. Fetch it best-effort so a prefs
	// hiccup can't fail the whole status call.
	if ar, err := c.acceptRoutes(ctx); err == nil {
		st.AcceptRoutes = ar
	}
	return st, nil
}

// acceptRoutes reads the current RouteAll preference from tailscaled.
func (c *localClient) acceptRoutes(ctx context.Context) (bool, error) {
	data, err := c.do(ctx, http.MethodGet, "/prefs", nil)
	if err != nil {
		return false, err
	}
	var prefs struct {
		RouteAll bool `json:"RouteAll"`
	}
	if err := json.Unmarshal(data, &prefs); err != nil {
		return false, err
	}
	return prefs.RouteAll, nil
}

func (c *localClient) Login(ctx context.Context) (string, error) {
	// Tell tailscaled to begin interactive login (idempotent if already going).
	if _, err := c.do(ctx, http.MethodPost, "/login-interactive", nil); err != nil {
		return "", err
	}

	// The auth URL isn't ready instantly; poll status until it appears (or the
	// node turns out to be logged in already).
	pollCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		st, err := c.Status(pollCtx)
		if err == nil {
			if st.AuthURL != "" {
				return st.AuthURL, nil
			}
			if st.BackendState == "Running" {
				return "", nil // already logged in
			}
		}
		select {
		case <-pollCtx.Done():
			return "", fmt.Errorf("timed out waiting for tailscale auth URL")
		case <-ticker.C:
		}
	}
}

func (c *localClient) Logout(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodPost, "/logout", nil)
	return err
}

func (c *localClient) SetExitNode(ctx context.Context, ip string) error {
	// Setting ExitNodeIP (empty clears it); allow LAN access while using it.
	return c.patchPrefs(ctx, map[string]any{
		"ExitNodeIP":                ip,
		"ExitNodeIPSet":             true,
		"ExitNodeAllowLANAccess":    true,
		"ExitNodeAllowLANAccessSet": true,
	})
}

func (c *localClient) SetAcceptRoutes(ctx context.Context, enabled bool) error {
	return c.patchPrefs(ctx, map[string]any{"RouteAll": enabled, "RouteAllSet": true})
}

func (c *localClient) SetRunning(ctx context.Context, up bool) error {
	return c.patchPrefs(ctx, map[string]any{"WantRunning": up, "WantRunningSet": true})
}

// patchPrefs applies a MaskedPrefs patch (each field paired with its <Field>Set
// flag) to tailscaled.
func (c *localClient) patchPrefs(ctx context.Context, masked map[string]any) error {
	body, err := json.Marshal(masked)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPatch, "/prefs", bytes.NewReader(body))
	return err
}

// do performs a LocalAPI request and returns the response body, turning non-200
// responses into errors.
func (c *localClient) do(ctx context.Context, method, path string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://"+localAPIHost+"/localapi/v0"+path, body)
	if err != nil {
		return nil, err
	}
	req.Host = localAPIHost
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tailscale localapi (is tailscaled running?): %w", err)
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	// Accept any 2xx: some endpoints (e.g. login-interactive) return 204 No Content.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tailscale localapi %s %s: %s: %s", method, path, resp.Status, firstLine(string(data)))
	}
	return data, nil
}

func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return "unknown error"
}
