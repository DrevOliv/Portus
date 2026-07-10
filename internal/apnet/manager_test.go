package apnet

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"portus/internal/config"
	"portus/internal/sysops"
)

// slogDiscard returns a logger that throws output away, for quiet tests.
func slogDiscard() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeNM is a no-op NMController that records SetManaged calls.
type fakeNM struct {
	calls []struct {
		iface   string
		managed bool
	}
}

func (f *fakeNM) SetManaged(_ context.Context, iface string, managed bool) error {
	f.calls = append(f.calls, struct {
		iface   string
		managed bool
	}{iface, managed})
	return nil
}

func testWifi() config.Wifi {
	return config.Wifi{
		ApIface:    "wlan0",
		ApSSID:     "MyPi",
		ApPassword: "pipipipi",
		Country:    "US",
	}
}

func TestApplyAPRendersFilesAndConverges(t *testing.T) {
	dir := t.TempDir()
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	m := NewManager(fake, &fakeNM{}, PathsUnder(dir), slogDiscard())

	if err := m.ApplyAP(context.Background(), testWifi()); err != nil {
		t.Fatalf("ApplyAP: %v", err)
	}

	// hostapd.conf should contain the SSID, passphrase, and country.
	hostapd := readForTest(t, m.paths.HostapdConf)
	for _, want := range []string{"ssid=MyPi", "wpa_passphrase=pipipipi", "country_code=US", "interface=wlan0"} {
		if !strings.Contains(hostapd, want) {
			t.Errorf("hostapd.conf missing %q\n---\n%s", want, hostapd)
		}
	}

	// dnsmasq drop-in should serve DHCP on the AP interface.
	dnsmasq := readForTest(t, m.paths.DnsmasqConf)
	if !strings.Contains(dnsmasq, "interface=wlan0") || !strings.Contains(dnsmasq, "dhcp-range=") {
		t.Errorf("dnsmasq config wrong:\n%s", dnsmasq)
	}

	// NM unmanaged drop-in should name the AP interface.
	unmanaged := readForTest(t, m.paths.NMUnmanaged)
	if !strings.Contains(unmanaged, "interface-name:wlan0") {
		t.Errorf("unmanaged.conf wrong:\n%s", unmanaged)
	}

	// It should have restarted both services and checked they're active. hostapd
	// runs under our own unit (see hostapdUnit).
	assertRan(t, fake, "systemctl restart portus-hostapd")
	assertRan(t, fake, "systemctl is-active portus-hostapd")
	assertRan(t, fake, "systemctl restart dnsmasq")
}

// ApplyAP must leave the clients it just addressed able to reach the internet.
// The ruleset travels on stdin rather than a file, so that's where to look.
func TestApplyAPInstallsNAT(t *testing.T) {
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	m := NewManager(fake, &fakeNM{}, PathsUnder(t.TempDir()), slogDiscard())

	if err := m.ApplyAP(context.Background(), testWifi()); err != nil {
		t.Fatalf("ApplyAP: %v", err)
	}

	assertRan(t, fake, "nft -f -")
	if got := stdinOf(t, fake, "nft"); got != renderNftables() {
		t.Errorf("nft was fed a different ruleset than we render:\n%s", got)
	}
}

// Reboot persistence: nothing writes these rules to disk, so the boot-time
// reconcile is the only thing that puts them back.
func TestReconcileInstallsNAT(t *testing.T) {
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	m := NewManager(fake, &fakeNM{}, PathsUnder(t.TempDir()), slogDiscard())

	cfg := config.Config{SetupComplete: true, Wifi: testWifi()}
	if err := m.Reconcile(context.Background(), cfg); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	assertRan(t, fake, "nft -f -")
}

// Before setup there is no AP, so nothing should touch the firewall.
func TestReconcileSkipsNATBeforeSetup(t *testing.T) {
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	m := NewManager(fake, &fakeNM{}, PathsUnder(t.TempDir()), slogDiscard())

	if err := m.Reconcile(context.Background(), config.Config{SetupComplete: false}); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("expected no commands before setup, ran: %+v", fake.Calls)
	}
}

// A rejected ruleset means clients have no internet, so it must fail the apply
// rather than logging and carrying on.
func TestApplyFirewallSurfacesNftFailure(t *testing.T) {
	fake := &sysops.FakeRunner{
		Result:    sysops.Result{Success: true},
		ResultFor: map[string]sysops.Result{"nft": {Stderr: "syntax error, unexpected masquerade"}},
	}
	m := NewManager(fake, &fakeNM{}, PathsUnder(t.TempDir()), slogDiscard())

	err := m.ApplyFirewall(context.Background())
	if err == nil {
		t.Fatal("expected ApplyFirewall to fail when nft rejects the ruleset")
	}
	if !strings.Contains(err.Error(), "syntax error") {
		t.Errorf("expected nft's stderr in the error, got: %v", err)
	}
}

func TestApplyAPRollsBackWhenHostapdFails(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(nil, &fakeNM{}, PathsUnder(dir), slogDiscard())

	// Seed a known-good previous hostapd.conf.
	if err := writeFile(m.paths.HostapdConf, "GOOD OLD CONFIG\n"); err != nil {
		t.Fatal(err)
	}

	// Runner that fails is-active for hostapd -> new config "won't come up".
	m.run = &failingActiveRunner{}

	err := m.ApplyAP(context.Background(), testWifi())
	if err == nil {
		t.Fatal("expected ApplyAP to fail when hostapd won't come up")
	}
	if got := readForTest(t, m.paths.HostapdConf); got != "GOOD OLD CONFIG\n" {
		t.Errorf("expected rollback to old config, got:\n%s", got)
	}
}

func TestReleaseAPFlushesIPAndReturnsToNM(t *testing.T) {
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	nm := &fakeNM{}
	m := NewManager(fake, nm, PathsUnder(t.TempDir()), slogDiscard())

	if err := m.ReleaseAP(context.Background(), "wlan0"); err != nil {
		t.Fatal(err)
	}

	// The stale AP static IP must be flushed...
	assertRan(t, fake, "ip addr flush dev wlan0")
	// ...and the interface handed back to NetworkManager.
	if len(nm.calls) != 1 || nm.calls[0].iface != "wlan0" || !nm.calls[0].managed {
		t.Errorf("expected SetManaged(wlan0, true), got %+v", nm.calls)
	}
}

func TestApplyAPRequiresInterface(t *testing.T) {
	m := NewManager(&sysops.FakeRunner{}, &fakeNM{}, PathsUnder(t.TempDir()), slogDiscard())
	if err := m.ApplyAP(context.Background(), config.Wifi{}); err == nil {
		t.Fatal("expected error when ApIface is empty")
	}
}

// failingActiveRunner succeeds at everything except `systemctl is-active`, which
// simulates a service that restarts but immediately dies.
type failingActiveRunner struct{}

func (r failingActiveRunner) Run(_ context.Context, name string, args ...string) sysops.Result {
	if name == "systemctl" && len(args) > 0 && args[0] == "is-active" {
		return sysops.Result{Success: false, Stderr: "inactive"}
	}
	return sysops.Result{Success: true}
}

func (r failingActiveRunner) RunInput(ctx context.Context, _ string, name string, args ...string) sysops.Result {
	return r.Run(ctx, name, args...)
}

func (r failingActiveRunner) RunStream(ctx context.Context, _ func(string), name string, args ...string) sysops.Result {
	return r.Run(ctx, name, args...)
}

func readForTest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

// stdinOf returns the stdin fed to the last invocation of the named command.
func stdinOf(t *testing.T, fake *sysops.FakeRunner, name string) string {
	t.Helper()
	for i := len(fake.Calls) - 1; i >= 0; i-- {
		if fake.Calls[i].Name == name {
			return fake.Calls[i].Stdin
		}
	}
	t.Fatalf("command never ran: %q", name)
	return ""
}

func assertRan(t *testing.T, fake *sysops.FakeRunner, cmd string) {
	t.Helper()
	for _, c := range fake.Calls {
		if strings.TrimSpace(c.Name+" "+strings.Join(c.Args, " ")) == cmd {
			return
		}
	}
	t.Errorf("expected command to run: %q", cmd)
}
