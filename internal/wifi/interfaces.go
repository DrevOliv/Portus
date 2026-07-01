package wifi

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// Interface is a wireless interface discovered on the device, with enough
// capability info for the setup wizard (and first-boot logic) to assign roles.
type Interface struct {
	Name      string `json:"name"`       // e.g. "wlan0"
	Type      string `json:"type"`       // current mode: "managed", "AP", ...
	APCapable bool   `json:"ap_capable"` // whether the radio can run as an access point

	phy string // internal: owning phy, e.g. "phy0" (used to query capabilities)
}

// Interfaces lists the wireless interfaces on the device. It reads the
// interface list from `iw dev`, then asks each radio (`iw phy <phy> info`)
// whether it supports AP mode.
func (s *Service) Interfaces(ctx context.Context) ([]Interface, error) {
	res := s.run.Run(ctx, "iw", "dev")
	if !res.Success {
		return nil, fmt.Errorf("listing wireless interfaces failed: %s", firstLine(res.Stderr))
	}
	ifaces := parseIwDev(res.Stdout)

	// AP capability is a property of the radio (phy), not the interface, so
	// query each phy once and cache the answer.
	apByPhy := make(map[string]bool)
	for i := range ifaces {
		phy := ifaces[i].phy
		capable, known := apByPhy[phy]
		if !known {
			r := s.run.Run(ctx, "iw", "phy", phy, "info")
			capable = r.Success && phySupportsAP(r.Stdout)
			apByPhy[phy] = capable
		}
		ifaces[i].APCapable = capable
	}
	return ifaces, nil
}

// PickRoles chooses sensible default role assignments from the detected
// interfaces, used to pre-fill the setup wizard:
//
//   - AP goes on an AP-capable radio, preferring the lowest-named one (wlan0,
//     the Pi's built-in radio, the most stable choice for an AP).
//   - upstream (the wifi client that reaches the internet) goes on a *different*
//     wireless interface if one exists (e.g. a USB dongle). If there's only one
//     radio, upstream is "" — it's assumed to be ethernet, since one radio can't
//     reliably be both an AP and a client at once.
func PickRoles(ifaces []Interface) (ap, upstream string) {
	var apCapable, allWifi []string
	for _, i := range ifaces {
		allWifi = append(allWifi, i.Name)
		if i.APCapable {
			apCapable = append(apCapable, i.Name)
		}
	}
	sort.Strings(apCapable)
	sort.Strings(allWifi)

	switch {
	case len(apCapable) > 0:
		ap = apCapable[0]
	case len(allWifi) > 0:
		ap = allWifi[0] // no AP-capable radio; best effort
	}

	for _, name := range allWifi {
		if name != ap {
			upstream = name
			break
		}
	}
	return ap, upstream
}

// parseIwDev extracts interfaces from `iw dev` output. The output is grouped by
// radio ("phy#0"), each with one or more "Interface <name>" blocks and a
// "type <mode>" line.
func parseIwDev(out string) []Interface {
	var ifaces []Interface
	curPhy := ""
	idx := -1 // index of the interface currently being filled

	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "phy#"):
			curPhy = "phy" + strings.TrimPrefix(line, "phy#")
		case strings.HasPrefix(line, "Interface "):
			ifaces = append(ifaces, Interface{
				Name: strings.TrimPrefix(line, "Interface "),
				phy:  curPhy,
			})
			idx = len(ifaces) - 1
		case strings.HasPrefix(line, "type ") && idx >= 0:
			ifaces[idx].Type = strings.TrimPrefix(line, "type ")
		}
	}
	return ifaces
}

// phySupportsAP reports whether `iw phy <phy> info` lists "AP" as a supported
// interface mode.
func phySupportsAP(out string) bool {
	inModes := false
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "Supported interface modes:"):
			inModes = true
		case inModes && strings.HasPrefix(line, "*"):
			if strings.TrimSpace(strings.TrimPrefix(line, "*")) == "AP" {
				return true
			}
		case inModes:
			inModes = false // the bullet list has ended
		}
	}
	return false
}
