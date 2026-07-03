package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultMountBase is where connected drives get mounted: one subfolder per
// device, e.g. /mnt/sda1.
const DefaultMountBase = "/mnt"

// Mount mounts a block device under the managed mount base and returns the
// mountpoint. The folder is named after the lsblk device name (e.g. /mnt/sda1)
// — safe and collision-free — while the drive's label is only for display (the
// Drives listing carries it). The filesystem type is auto-detected. The daemon
// runs as root, so no sudo/polkit is involved.
func (s *Service) Mount(ctx context.Context, device string) (string, error) {
	if err := validateDevice(device); err != nil {
		return "", err
	}
	mountpoint := filepath.Join(s.mountBase, filepath.Base(device))

	if err := os.MkdirAll(mountpoint, 0o755); err != nil {
		return "", fmt.Errorf("preparing mountpoint: %w", err)
	}

	res := s.run.Run(ctx, "mount", device, mountpoint)
	if !res.Success {
		// Clean up the (empty) mountpoint we just made so a failed mount doesn't
		// litter the base directory.
		_ = os.Remove(mountpoint)
		return "", fmt.Errorf("mounting %s: %s", device, firstLine(res.Stderr))
	}
	return mountpoint, nil
}

// Unmount unmounts a device and removes its managed mountpoint if we created it.
func (s *Service) Unmount(ctx context.Context, device string) error {
	if err := validateDevice(device); err != nil {
		return err
	}

	res := s.run.Run(ctx, "umount", device)
	if !res.Success {
		return fmt.Errorf("unmounting %s: %s", device, firstLine(res.Stderr))
	}

	// Best-effort tidy-up: remove the now-empty managed mountpoint.
	_ = os.Remove(filepath.Join(s.mountBase, filepath.Base(device)))
	return nil
}

// UnmountAll unmounts every drive currently mounted under the managed base and
// removes the now-empty mountpoints. It's meant to run on shutdown so the Pi
// never powers off with a drive still mounted (which risks a dirty filesystem
// on removal). Best-effort: it attempts every mount and returns the first error.
func (s *Service) UnmountAll(ctx context.Context) error {
	entries, err := os.ReadDir(s.mountBase)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // nothing has ever been mounted
		}
		return fmt.Errorf("reading mount base: %w", err)
	}

	var firstErr error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		mountpoint := filepath.Join(s.mountBase, e.Name())
		if res := s.run.Run(ctx, "umount", mountpoint); !res.Success {
			if firstErr == nil {
				firstErr = fmt.Errorf("unmounting %s: %s", mountpoint, firstLine(res.Stderr))
			}
			continue
		}
		_ = os.Remove(mountpoint)
	}
	return firstErr
}

// validateDevice rejects anything that isn't a plain /dev block-device path, so
// a mount request can't be pointed at an arbitrary location.
func validateDevice(device string) error {
	if !strings.HasPrefix(device, "/dev/") {
		return fmt.Errorf("device must be a /dev path")
	}
	if device != filepath.Clean(device) || strings.Contains(device, "..") {
		return fmt.Errorf("invalid device path")
	}
	if filepath.Base(device) == "" {
		return fmt.Errorf("invalid device path")
	}
	return nil
}
