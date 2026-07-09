// Package system performs host-level operations that aren't tied to networking:
// today, setting the system admin user's password so it matches the web UI
// password. (The admin user itself is created in the image, not here.)
package system

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"portus/internal/sysops"
)

// Service performs system operations via the command runner.
type Service struct {
	run  sysops.Runner
	user string // the login user whose password we manage (from env, default "admin")
	log  *slog.Logger
}

// New builds a Service. user is the login account whose password gets synced
// with the web admin password (configurable via env at the composition root).
func New(run sysops.Runner, user string, log *slog.Logger) *Service {
	return &Service{run: run, user: user, log: log}
}

// SetLoginPassword sets the managed user's system password to password, so it
// matches the web UI credential. It runs as root via chpasswd, which reads
// "user:password" from stdin (no shell, no injection).
func (s *Service) SetLoginPassword(ctx context.Context, password string) error {
	res := s.run.RunInput(ctx, s.user+":"+password, "chpasswd")
	if !res.Success {
		return fmt.Errorf("setting password for %q: %s", s.user, firstLine(res.Stderr))
	}
	s.log.Info("updated login password", "user", s.user)
	return nil
}

// Shutdown powers the device off cleanly via systemd. `systemctl poweroff`
// queues the shutdown and returns, so the caller can still send a response
// before the machine goes down. Runs as root (the daemon does), so no polkit
// prompt.
func (s *Service) Shutdown(ctx context.Context) error {
	res := s.run.Run(ctx, "systemctl", "poweroff")
	if !res.Success {
		return fmt.Errorf("powering off: %s", firstLine(res.Stderr))
	}
	s.log.Info("shutdown requested")
	return nil
}

// Reboot restarts the device via systemd. Like Shutdown, `systemctl reboot`
// queues the job and returns, so a response can be sent first.
func (s *Service) Reboot(ctx context.Context) error {
	res := s.run.Run(ctx, "systemctl", "reboot")
	if !res.Success {
		return fmt.Errorf("rebooting: %s", firstLine(res.Stderr))
	}
	s.log.Info("reboot requested")
	return nil
}

func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return "unknown error"
}
