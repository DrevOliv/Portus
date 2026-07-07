package wifi

import (
	"context"
	"reflect"
	"testing"
)

func TestFakeBackendConnectRecordsCall(t *testing.T) {
	fake := NewFakeBackend()

	err := fake.Connect(context.Background(), ConnectParams{SSID: "HomeNet", Password: "secret", Iface: "wlan1"})
	if err != nil {
		t.Fatalf("Connect returned error: %v", err)
	}

	if len(fake.ConnectCalls) != 1 {
		t.Fatalf("got %d connect calls, want 1", len(fake.ConnectCalls))
	}
	got := fake.ConnectCalls[0]
	want := ConnectCall{SSID: "HomeNet", Password: "secret", Iface: "wlan1"}
	if got != want {
		t.Errorf("connect call = %+v, want %+v", got, want)
	}
}

func TestFakeBackendConnectPropagatesError(t *testing.T) {
	fake := NewFakeBackend()
	fake.ConnectErr = context.DeadlineExceeded

	if err := fake.Connect(context.Background(), ConnectParams{SSID: "X", Iface: "wlan1"}); err == nil {
		t.Fatal("expected Connect to return the configured error")
	}
}

func TestPickRoles(t *testing.T) {
	tests := []struct {
		name         string
		ifaces       []Interface
		wantAP       string
		wantUpstream string
	}{
		{
			name:         "two radios: AP-capable built-in + dongle",
			ifaces:       []Interface{{Name: "wlan1"}, {Name: "wlan0", APCapable: true}},
			wantAP:       "wlan0", // AP-capable, lowest-named
			wantUpstream: "wlan1", // the other radio
		},
		{
			name:         "single radio: ethernet upstream assumed",
			ifaces:       []Interface{{Name: "wlan0", APCapable: true}},
			wantAP:       "wlan0",
			wantUpstream: "", // no second radio -> ethernet upstream
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ap, upstream := PickRoles(tc.ifaces)
			if ap != tc.wantAP || upstream != tc.wantUpstream {
				t.Errorf("PickRoles = (%q, %q), want (%q, %q)", ap, upstream, tc.wantAP, tc.wantUpstream)
			}
		})
	}
}

func TestDedupeStrongest(t *testing.T) {
	in := []Network{
		{SSID: "A", Signal: 40, Security: "WPA2"},
		{SSID: "A", Signal: 70, Security: "WPA2"}, // stronger reading of A
		{SSID: "", Signal: 99},                    // hidden -> dropped
		{SSID: "B", Signal: 55, Security: "Open"},
	}
	got := dedupeStrongest(in)
	want := []Network{
		{SSID: "A", Signal: 70, Security: "WPA2"}, // sorted by signal desc
		{SSID: "B", Signal: 55, Security: "Open"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dedupeStrongest() = %v, want %v", got, want)
	}
}
