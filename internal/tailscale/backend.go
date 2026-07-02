// Package tailscale talks to the local tailscaled daemon over its LocalAPI unix
// socket (the same API the `tailscale` CLI uses) with a tiny net/http client —
// no CLI shelling and no heavy tailscale.com dependency.
//
// Everything goes through the Backend interface, so the real socket client can
// be swapped for a fake on macOS/dev/tests.
package tailscale

import (
	"context"
	"sort"
)

// Status is the subset of tailscaled's status (and prefs) we surface.
type Status struct {
	BackendState string     `json:"backend_state"` // "Running", "Stopped", "NeedsLogin", ...
	Online       bool       `json:"online"`
	Self         string     `json:"self"`          // this node's hostname
	AuthURL      string     `json:"auth_url"`      // login URL to open, when a login is pending
	ExitNode     string     `json:"exit_node"`     // hostname of the exit node in use, "" if none
	AcceptRoutes bool       `json:"accept_routes"` // accepting subnet routes (prefs.RouteAll)
	ExitNodes    []ExitNode `json:"exit_nodes"`
}

// ExitNode is a peer that can serve as an exit node.
type ExitNode struct {
	HostName string `json:"host_name"`
	IP       string `json:"ip"` // Tailscale IP, used to select it
	Online   bool   `json:"online"`
	Active   bool   `json:"active"` // currently the exit node in use
}

// Backend is everything the app needs from tailscaled.
type Backend interface {
	Status(ctx context.Context) (*Status, error)
	// Login starts interactive login and returns an auth URL to open in a
	// browser. Returns "" if the node is already logged in.
	Login(ctx context.Context) (authURL string, err error)
	// Logout signs the node out of its tailnet.
	Logout(ctx context.Context) error
	// SetExitNode routes traffic through the exit node at the given Tailscale IP.
	// An empty ip clears the exit node.
	SetExitNode(ctx context.Context, ip string) error
	// SetAcceptRoutes toggles accepting subnet routes advertised by peers.
	SetAcceptRoutes(ctx context.Context, enabled bool) error
	// SetRunning connects (up) or disconnects (down) tailscaled.
	SetRunning(ctx context.Context, up bool) error
}

// rawStatus mirrors the fields we need from tailscaled's JSON status.
type rawStatus struct {
	BackendState string
	AuthURL      string
	Self         *rawNode
	Peer         map[string]*rawNode
}

type rawNode struct {
	HostName       string
	TailscaleIPs   []string
	Online         bool
	ExitNode       bool // currently the exit node in use
	ExitNodeOption bool // offers to be an exit node
}

// toStatus converts the raw tailscaled status into our trimmed Status.
func (r *rawStatus) toStatus() *Status {
	s := &Status{BackendState: r.BackendState, AuthURL: r.AuthURL}
	if r.Self != nil {
		s.Online = r.Self.Online
		s.Self = r.Self.HostName
	}
	for _, p := range r.Peer {
		if p == nil || !p.ExitNodeOption {
			continue
		}
		ip := ""
		if len(p.TailscaleIPs) > 0 {
			ip = p.TailscaleIPs[0]
		}
		s.ExitNodes = append(s.ExitNodes, ExitNode{
			HostName: p.HostName,
			IP:       ip,
			Online:   p.Online,
			Active:   p.ExitNode,
		})
		if p.ExitNode {
			s.ExitNode = p.HostName
		}
	}
	sort.Slice(s.ExitNodes, func(i, j int) bool { return s.ExitNodes[i].HostName < s.ExitNodes[j].HostName })
	return s
}
