package storage

import (
	"context"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
)

// remoteSSHOptions make an interactive browse fail fast rather than hang: no
// password prompts and a bounded connect timeout. The identity (key, known_hosts,
// host-key policy) is prepended separately from the Service's SSHIdentity. (The
// rsync transport uses its own, resilience-tuned options.)
var remoteSSHOptions = []string{
	"-o", "BatchMode=yes",
	"-o", "ConnectTimeout=10",
}

// multiplexOptions reuse a single SSH connection across the many small `ls`
// calls a folder-browse makes: the first opens a master connection that lingers
// briefly (ControlPersist), and later calls ride it — skipping the TCP + key
// handshake each time. This is the difference between snappy and painfully slow
// browsing over a high-latency link. The socket lives in the temp dir, keyed by
// a hash of the connection (%C).
func multiplexOptions() []string {
	return []string{
		"-o", "ControlMaster=auto",
		"-o", "ControlPath=" + filepath.Join(os.TempDir(), "portus-ssh-%C"),
		"-o", "ControlPersist=30s",
	}
}

// RemoteBrowse lists a folder on the destination server over ssh. An empty path
// defaults to the server's root. Directories sort first and are navigable.
func (s *Service) RemoteBrowse(ctx context.Context, server Server, path string) (*Listing, error) {
	if err := validateServer(server); err != nil {
		return nil, err
	}
	if path == "" {
		path = "/"
	}
	path = pathpkg.Clean(path)

	// -1 one per line, -A hidden (but not . / ..), -p append "/" to directories.
	res := s.run.Run(ctx, "ssh", s.sshArgs(server, true, "ls -1Ap -- "+shellQuote(path))...)
	if !res.Success {
		return nil, fmt.Errorf("browsing %s: %s", path, firstLine(res.Stderr))
	}

	entries := []Entry{} // non-nil so an empty folder marshals as [] not null
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		name := strings.TrimRight(line, "\r")
		if name == "" {
			continue
		}
		isDir := strings.HasSuffix(name, "/")
		name = strings.TrimSuffix(name, "/")
		if name == "" {
			continue
		}
		entries = append(entries, Entry{Name: name, Path: pathpkg.Join(path, name), IsDir: isDir})
	}

	sortEntries(entries)
	parent := ""
	if path != "/" {
		parent = pathpkg.Dir(path)
	}
	return &Listing{Path: path, Parent: parent, Entries: entries}, nil
}

// RemoteMkdir creates a folder (and any missing parents) on the destination
// server — the "create a new folder" step of choosing a backup destination.
func (s *Service) RemoteMkdir(ctx context.Context, server Server, path string) error {
	if err := validateServer(server); err != nil {
		return err
	}
	if path == "" {
		return fmt.Errorf("path is required")
	}
	path = pathpkg.Clean(path)

	res := s.run.Run(ctx, "ssh", s.sshArgs(server, true, "mkdir -p -- "+shellQuote(path))...)
	if !res.Success {
		return fmt.Errorf("creating %s: %s", path, firstLine(res.Stderr))
	}
	return nil
}

// TestServer checks the destination server is reachable with the configured
// credentials by running a trivial remote command (`true`) over ssh. It returns
// nil when the connection + auth succeed, or an error describing why not — this
// backs the "Test connection" button so the user gets instant feedback before
// starting a backup.
func (s *Service) TestServer(ctx context.Context, server Server) error {
	if err := validateServer(server); err != nil {
		return err
	}
	res := s.run.Run(ctx, "ssh", s.sshArgs(server, false, "true")...)
	if !res.Success {
		return fmt.Errorf("%s", firstLine(res.Stderr))
	}
	return nil
}

// sshArgs builds the ssh argument list: the port, our identity (key +
// known_hosts), the connection options, the target, and the single remote
// command string (parsed by the remote shell, which is why the path inside it is
// shell-quoted).
//
// multiplex reuses a shared master connection — great for the rapid `ls` calls of
// folder browsing, but wrong for a one-shot health check: a stalled/saturated
// master (e.g. while a backup is hogging the uplink) would make the check hang on
// a connection it doesn't own. So the connection test passes multiplex=false to
// get a fresh, independent connection.
func (s *Service) sshArgs(server Server, multiplex bool, remoteCmd string) []string {
	port := server.Port
	if port == 0 {
		port = 22
	}
	args := []string{"-p", strconv.Itoa(port)}
	if s.identity != nil {
		args = append(args, s.identity.SSHOptions()...)
	}
	args = append(args, remoteSSHOptions...)
	if multiplex {
		args = append(args, multiplexOptions()...)
	}
	args = append(args, server.User+"@"+server.Host, remoteCmd)
	return args
}

// validateServer checks the destination server is configured enough to reach.
func validateServer(server Server) error {
	if server.Host == "" || server.User == "" {
		return fmt.Errorf("no destination server configured in rsync settings")
	}
	return nil
}

// shellQuote wraps s in single quotes for safe use inside a remote shell
// command, escaping any embedded single quotes. Our own side never invokes a
// shell, but ssh hands the command string to the remote shell to parse.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
