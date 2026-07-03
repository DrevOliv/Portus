package storage

import (
	"context"
	"encoding/json"
	"fmt"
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

// Drives lists attached filesystems: every block device or partition that has a
// filesystem (so a mountable target), flattened from lsblk's device tree. Whole
// disks with only a partition table are omitted; their partitions appear.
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
	var walk func(d lsblkDevice)
	walk = func(d lsblkDevice) {
		if fs := deref(d.FSType); fs != "" {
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
			walk(c)
		}
	}
	for _, d := range out.Blockdevices {
		walk(d)
	}
	return drives, nil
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
