package apnet

import "testing"

// Realistic `hostapd_cli all_sta` output: two associated stations, each a bare
// MAC line followed by attribute lines. Includes a multi-value signal and some
// attributes we ignore, to exercise the parser fully.
const sampleAllSta = `aa:bb:cc:dd:ee:01
flags=[AUTH][ASSOC][AUTHORIZED][WMM][HT]
aid=1
capability=0x11
listen_interval=10
supported_rates=8c 12 98 24 b0 48 60 6c
rx_packets=1200
tx_packets=3400
rx_bytes=150000
tx_bytes=250000
inactive_msec=40
signal=-52 -60
connected_time=3600
aa:bb:cc:dd:ee:02
flags=[AUTH][ASSOC][AUTHORIZED]
aid=2
rx_bytes=10
tx_bytes=20
signal=-71
connected_time=45
`

func TestParseStations(t *testing.T) {
	got := parseStations(sampleAllSta)
	if len(got) != 2 {
		t.Fatalf("expected 2 stations, got %d: %+v", len(got), got)
	}

	s0 := got[0]
	if s0.MAC != "aa:bb:cc:dd:ee:01" {
		t.Errorf("station 0 MAC = %q", s0.MAC)
	}
	if s0.Signal != -52 { // first value of the multi-value signal
		t.Errorf("station 0 signal = %d, want -52", s0.Signal)
	}
	if s0.Connected != 3600 {
		t.Errorf("station 0 connected = %d, want 3600", s0.Connected)
	}
	if s0.RxBytes != 150000 || s0.TxBytes != 250000 {
		t.Errorf("station 0 bytes rx=%d tx=%d", s0.RxBytes, s0.TxBytes)
	}

	if got[1].MAC != "aa:bb:cc:dd:ee:02" || got[1].Signal != -71 {
		t.Errorf("station 1 = %+v", got[1])
	}
}

func TestParseStationsEmpty(t *testing.T) {
	// hostapd_cli prints nothing when no stations are associated.
	if got := parseStations(""); len(got) != 0 {
		t.Errorf("expected no stations, got %+v", got)
	}
	// Junk with no MAC header should be ignored, not panic.
	if got := parseStations("signal=-40\nconnected_time=5\n"); len(got) != 0 {
		t.Errorf("expected attributes without a MAC to be ignored, got %+v", got)
	}
}
