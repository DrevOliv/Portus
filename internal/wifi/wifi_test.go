package wifi

import (
	"context"
	"reflect"
	"testing"

	"portable-router/internal/sysops"
)

func TestConnectBuildsCommand(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantArgs []string
	}{
		{
			name:     "with password",
			password: "hunter2",
			wantArgs: []string{"device", "wifi", "connect", "MyNet", "ifname", "wlan0", "password", "hunter2"},
		},
		{
			name:     "open network omits password",
			password: "",
			wantArgs: []string{"device", "wifi", "connect", "MyNet", "ifname", "wlan0"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &sysops.FakeRunner{}
			svc := New(fake, nil)

			if err := svc.Connect(context.Background(), "MyNet", tc.password, "wlan0"); err != nil {
				t.Fatalf("Connect returned error: %v", err)
			}

			call, ok := fake.LastCall()
			if !ok {
				t.Fatal("expected a command to be run")
			}
			if call.Name != "nmcli" {
				t.Errorf("command = %q, want nmcli", call.Name)
			}
			if !reflect.DeepEqual(call.Args, tc.wantArgs) {
				t.Errorf("args = %v\nwant  %v", call.Args, tc.wantArgs)
			}
		})
	}
}

func TestConnectPropagatesFailure(t *testing.T) {
	fake := &sysops.FakeRunner{
		Result: sysops.Result{Success: false, Stderr: "Error: No network with SSID 'Ghost' found."},
	}
	svc := New(fake, nil)

	err := svc.Connect(context.Background(), "Ghost", "", "wlan0")
	if err == nil {
		t.Fatal("expected an error when nmcli fails")
	}
}

func TestParseScan(t *testing.T) {
	// Realistic `nmcli -t -f SSID,SIGNAL,SECURITY device wifi list` output,
	// including a duplicate SSID (two access points), an empty/hidden SSID,
	// an open network (empty security), and an SSID with an escaped colon.
	out := "" +
		"HomeNet:72:WPA2\n" +
		"HomeNet:40:WPA2\n" + // weaker reading of the same SSID
		"Cafe\\:Free:55:\n" + // escaped ':' in name, open network
		":88:WPA2\n" + // hidden SSID -> skipped
		"\n" // trailing blank line

	got := parseScan(out)

	want := []Network{
		{SSID: "HomeNet", Signal: 72, Security: "WPA2"}, // strongest reading kept
		{SSID: "Cafe:Free", Signal: 55, Security: "Open"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseScan() =\n  %v\nwant\n  %v", got, want)
	}
}
