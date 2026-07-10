package apnet

import (
	"strings"
	"testing"
)

func TestRenderNftablesMasqueradesTheAPSubnet(t *testing.T) {
	rs := renderNftables()

	for _, want := range []string{
		"table inet portus",
		"type nat hook postrouting priority srcnat",
		"ip saddr " + apSubnetCIDR,
		"ip daddr != " + apSubnetCIDR,
		"masquerade",
	} {
		if !strings.Contains(rs, want) {
			t.Errorf("ruleset missing %q\n---\n%s", want, rs)
		}
	}
}

// The rule must not name an uplink interface: matching on the source subnet is
// what lets it survive an ethernet<->wifi uplink change without re-rendering.
func TestRenderNftablesIsInterfaceIndependent(t *testing.T) {
	rs := renderNftables()
	for _, forbidden := range []string{"oifname", "iifname", "eth0", "wlan"} {
		if strings.Contains(rs, forbidden) {
			t.Errorf("ruleset pins to an interface via %q; it must match on the subnet\n---\n%s", forbidden, rs)
		}
	}
}

// `add` must precede `delete`, or the delete fails on a first run; the table is
// then defined. All three land in one atomic `nft -f` transaction.
func TestRenderNftablesReplacesTableAtomically(t *testing.T) {
	rs := renderNftables()

	add := strings.Index(rs, "add table inet portus")
	del := strings.Index(rs, "delete table inet portus")
	def := strings.Index(rs, "table inet portus {")

	if add < 0 || del < 0 || def < 0 {
		t.Fatalf("expected add, delete and definition of the table\n---\n%s", rs)
	}
	if !(add < del && del < def) {
		t.Errorf("expected add(%d) < delete(%d) < define(%d)\n---\n%s", add, del, def, rs)
	}
	if strings.Contains(rs, "flush table") {
		t.Error("flush table leaves stale chains behind; delete+recreate instead")
	}
}

// We add only a nat chain. A filter chain with `policy drop` would blackhole
// tailscale's and docker's forwarded traffic, since base chains from every table
// run at the same hook and any drop is terminal.
func TestRenderNftablesDropsNothing(t *testing.T) {
	rs := renderNftables()
	if strings.Contains(rs, "policy drop") {
		t.Errorf("ruleset sets policy drop; it must not\n---\n%s", rs)
	}
	if strings.Contains(rs, "hook forward") {
		t.Errorf("no forward chain is needed yet (ip_forward=1, default policy accept)\n---\n%s", rs)
	}
}
