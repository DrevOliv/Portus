package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// lsblkDevice mirrors the fields we request from `lsblk -J`. Nullable columns
// (fstype/label/mountpoint) come back as JSON null, so they're pointers.
type lsblkDevice struct {
	Name       string        `json:"name"`
	Path       string        `json:"path"`
	Size       string        `json:"size"`
	FSType     *string       `json:"fstype"`
	Label      *string       `json:"label"`
	Mountpoint *string       `json:"mountpoint"`
	Children   []lsblkDevice `json:"children"`
}

type lsblkOutput struct {
	Blockdevices []lsblkDevice `json:"blockdevices"`
}

// Drives lists external, mountable filesystems — the drives a user would back
// up from (USB sticks, external SSDs, extra SD cards). It flattens lsblk's
// device tree but deliberately hides the Pi's own storage: the whole disk that
// hosts the OS (any partition mounted at "/" or under /boot, e.g. the boot SD's
// bootfs/rootfs) and virtual devices (zram/swap) are skipped, so the list only
// shows real removable data drives.
func (s *Service) Drives(ctx context.Context) ([]Drive, error) {
	// -e 7 drops loopback devices; the -o list is the columns we surface.
	res := s.run.Run(ctx, "lsblk", "-J", "-e", "7", "-o", "NAME,PATH,SIZE,FSTYPE,LABEL,MOUNTPOINT")
	if !res.Success {
		return nil, fmt.Errorf("listing drives: %s", firstLine(res.Stderr))
	}

	var out lsblkOutput
	if err := json.Unmarshal([]byte(res.Stdout), &out); err != nil {
		return nil, fmt.Errorf("parsing lsblk output: %w", err)
	}

	var drives []Drive
	var collect func(d lsblkDevice)
	collect = func(d lsblkDevice) {
		if fs := deref(d.FSType); fs != "" && !isSwapFS(fs) {
			drives = append(drives, Drive{
				Name:       d.Name,
				Path:       d.Path,
				Size:       d.Size,
				FSType:     fs,
				Label:      deref(d.Label),
				Mountpoint: deref(d.Mountpoint),
			})
		}
		for _, c := range d.Children {
			collect(c)
		}
	}
	for _, d := range out.Blockdevices {
		if isSystemDisk(d) || isVirtualDevice(d) {
			continue // the OS disk and zram/swap are not backup sources
		}
		collect(d)
	}
	return drives, nil
}

// isSystemDisk reports whether a whole device hosts the operating system: any
// partition anywhere in its tree is mounted at "/" or under /boot. The Pi's
// boot SD card (or a boot USB) matches and is hidden entirely, along with all
// its partitions.
func isSystemDisk(d lsblkDevice) bool {
	return isSystemMount(deref(d.Mountpoint)) || slices.ContainsFunc(d.Children, isSystemDisk)
}

// isSystemMount reports whether a mountpoint belongs to the OS install.
func isSystemMount(mp string) bool {
	return mp == "/" || mp == "/boot" || strings.HasPrefix(mp, "/boot/")
}

// isVirtualDevice drops non-storage block devices — zram (compressed RAM swap)
// and anything formatted as swap — which aren't real drives to back up from.
func isVirtualDevice(d lsblkDevice) bool {
	return strings.HasPrefix(d.Name, "zram") || isSwapFS(deref(d.FSType))
}

// isSwapFS reports whether an lsblk fstype denotes swap (it reports "swap", and
// the mountpoint reads "[SWAP]").
func isSwapFS(fs string) bool {
	return fs == "swap" || fs == "[SWAP]"
}

// deref returns the pointed-to string, or "" for nil.
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// firstLine returns the first non-blank line of s, or "unknown error".
func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return "unknown error"
}
