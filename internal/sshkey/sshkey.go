// Package sshkey manages the daemon's own SSH identity — the keypair Portus uses
// to authenticate to the remote backup server. Backups run unattended, so
// password/keyboard-interactive auth is a non-starter: instead the daemon holds
// a persistent private key and the user authorizes its public key on the server
// once. Both the folder browser (internal/storage) and the rsync job transport
// (internal/jobs) use this same identity.
package sshkey

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"portus/internal/sysops"
)

// Manager owns the keypair in a single directory (private key, public key, and a
// persistent known_hosts). It shells out to ssh-keygen through the runner so it
// can be faked in tests/dev.
type Manager struct {
	dir string
	run sysops.Runner
}

// New builds a Manager storing its key material under dir (created on first use
// with 0700 perms).
func New(run sysops.Runner, dir string) *Manager {
	return &Manager{dir: dir, run: run}
}

// PrivateKeyPath / PublicKeyPath / KnownHostsPath are the files the identity
// lives in. They're stable so callers (ssh, rsync) can reference them directly.
func (m *Manager) PrivateKeyPath() string { return filepath.Join(m.dir, "id_ed25519") }
func (m *Manager) PublicKeyPath() string  { return m.PrivateKeyPath() + ".pub" }
func (m *Manager) KnownHostsPath() string { return filepath.Join(m.dir, "known_hosts") }

// Ensure generates the keypair if it doesn't exist yet. It's safe to call on
// every startup and before serving the public key — a no-op once the key exists.
func (m *Manager) Ensure(ctx context.Context) error {
	if _, err := os.Stat(m.PrivateKeyPath()); err == nil {
		return nil // already have a key
	}
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return fmt.Errorf("preparing key directory: %w", err)
	}
	// ed25519: small, fast, universally supported. Empty passphrase (-N "") so the
	// daemon can use it unattended; the directory is root-only (0700).
	res := m.run.Run(ctx, "ssh-keygen", "-t", "ed25519", "-N", "", "-C", "portus", "-f", m.PrivateKeyPath())
	if !res.Success {
		return fmt.Errorf("generating ssh key: %s", firstLine(res.Stderr))
	}
	return nil
}

// PublicKey returns the public key line to show the user (so they can authorize
// it on the backup server). Call Ensure first.
func (m *Manager) PublicKey() (string, error) {
	b, err := os.ReadFile(m.PublicKeyPath())
	if err != nil {
		return "", fmt.Errorf("reading public key: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

// SSHOptions are the ssh -i/-o flags that make a connection use this identity:
// only our key (never the caller's default keys or an agent), a persistent
// known_hosts, and trust-on-first-use for a new host key. Connection tuning
// (BatchMode, timeouts, keepalives) stays with each caller. Both the storage
// browser and the rsync transport prepend these.
func (m *Manager) SSHOptions() []string {
	return []string{
		"-i", m.PrivateKeyPath(),
		"-o", "IdentitiesOnly=yes",
		"-o", "UserKnownHostsFile=" + m.KnownHostsPath(),
		"-o", "StrictHostKeyChecking=accept-new",
	}
}

// firstLine returns the first non-blank line of s, or a generic message.
func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return "unknown error"
}
