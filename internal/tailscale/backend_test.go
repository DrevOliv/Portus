package tailscale

import (
	"encoding/json"
	"testing"
)

// A trimmed but realistic tailscaled `status` JSON: self online, two peers that
// offer to be exit nodes (one active), and one peer that doesn't.
const sampleStatus = `{
  "BackendState": "Running",
  "Self": { "HostName": "portable-router", "Online": true, "TailscaleIPs": ["100.100.100.100"] },
  "Peer": {
    "aaa": { "HostName": "office-gw",   "Online": true,  "ExitNodeOption": true,  "ExitNode": true,  "TailscaleIPs": ["100.64.0.2"] },
    "bbb": { "HostName": "home-server", "Online": true,  "ExitNodeOption": true,  "ExitNode": false, "TailscaleIPs": ["100.64.0.1"] },
    "ccc": { "HostName": "laptop",      "Online": false, "ExitNodeOption": false, "ExitNode": false, "TailscaleIPs": ["100.64.0.9"] }
  }
}`

func TestToStatusParsesExitNodes(t *testing.T) {
	var raw rawStatus
	if err := json.Unmarshal([]byte(sampleStatus), &raw); err != nil {
		t.Fatal(err)
	}
	st := raw.toStatus()

	if st.BackendState != "Running" || !st.Online || st.Self != "portable-router" {
		t.Errorf("self/state wrong: %+v", st)
	}
	// Only the two ExitNodeOption peers, sorted by hostname (home-server, office-gw).
	if len(st.ExitNodes) != 2 {
		t.Fatalf("got %d exit nodes, want 2: %+v", len(st.ExitNodes), st.ExitNodes)
	}
	if st.ExitNodes[0].HostName != "home-server" || st.ExitNodes[1].HostName != "office-gw" {
		t.Errorf("exit nodes not sorted by hostname: %+v", st.ExitNodes)
	}
	if st.ExitNodes[0].IP != "100.64.0.1" {
		t.Errorf("exit node IP = %q, want 100.64.0.1", st.ExitNodes[0].IP)
	}
	// office-gw is the active exit node.
	if st.ExitNode != "office-gw" {
		t.Errorf("active exit node = %q, want office-gw", st.ExitNode)
	}
	if !st.ExitNodes[1].Active {
		t.Errorf("office-gw should be marked active")
	}
}
