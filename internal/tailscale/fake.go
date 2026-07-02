package tailscale

import "context"

// FakeBackend is a stand-in for the real tailscaled socket client. It returns a
// canned status and records mutations, so the app runs on macOS.
type FakeBackend struct {
	StatusValue Status

	ExitNodeCalls     []string // ip passed to SetExitNode ("" = cleared)
	AcceptRoutesCalls []bool
	RunningCalls      []bool
	LoginCalls        int
	LogoutCalls       int
}

var _ Backend = (*FakeBackend)(nil)

// NewFakeBackend returns a fake with a realistic status: online, no exit node in
// use, and two exit-node options to choose from.
func NewFakeBackend() *FakeBackend {
	return &FakeBackend{
		StatusValue: Status{
			BackendState: "Running",
			Online:       true,
			Self:         "portable-router",
			ExitNode:     "",
			ExitNodes: []ExitNode{
				{HostName: "home-server", IP: "100.64.0.1", Online: true},
				{HostName: "office-gw", IP: "100.64.0.2", Online: false},
			},
		},
	}
}

func (f *FakeBackend) Status(_ context.Context) (*Status, error) {
	s := f.StatusValue
	return &s, nil
}

func (f *FakeBackend) Login(_ context.Context) (string, error) {
	f.LoginCalls++
	return "https://login.tailscale.com/a/fake-dev-url", nil
}

func (f *FakeBackend) Logout(_ context.Context) error {
	f.LogoutCalls++
	return nil
}

func (f *FakeBackend) SetExitNode(_ context.Context, ip string) error {
	f.ExitNodeCalls = append(f.ExitNodeCalls, ip)
	// Reflect the choice in status so a re-fetch shows it (mirrors real prefs).
	f.StatusValue.ExitNode = ""
	for i := range f.StatusValue.ExitNodes {
		active := f.StatusValue.ExitNodes[i].IP == ip
		f.StatusValue.ExitNodes[i].Active = active
		if active {
			f.StatusValue.ExitNode = f.StatusValue.ExitNodes[i].HostName
		}
	}
	return nil
}

func (f *FakeBackend) SetAcceptRoutes(_ context.Context, enabled bool) error {
	f.AcceptRoutesCalls = append(f.AcceptRoutesCalls, enabled)
	f.StatusValue.AcceptRoutes = enabled // persist so Status reflects it
	return nil
}

func (f *FakeBackend) SetRunning(_ context.Context, up bool) error {
	f.RunningCalls = append(f.RunningCalls, up)
	return nil
}
