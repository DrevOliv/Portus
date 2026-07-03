package storage

import (
	"context"
	"fmt"
	pathpkg "path"
	"strconv"
	"strings"
)

// remoteSSHOptions make an interactive browse fail fast rather than hang: no
// password prompts, a bounded connect timeout, and trust-on-first-use for a new
// host key. (The rsync transport uses its own, resilience-tuned options.)
var remoteSSHOptions = []string{
	"-o", "BatchMode=yes",
	"-o", "ConnectTimeout=10",
	"-o", "StrictHostKeyChecking=accept-new",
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
	res := s.run.Run(ctx, "ssh", sshArgs(server, "ls -1Ap -- "+shellQuote(path))...)
	if !res.Success {
		return nil, fmt.Errorf("browsing %s: %s", path, firstLine(res.Stderr))
	}

	var entries []Entry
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

	res := s.run.Run(ctx, "ssh", sshArgs(server, "mkdir -p -- "+shellQuote(path))...)
	if !res.Success {
		return fmt.Errorf("creating %s: %s", path, firstLine(res.Stderr))
	}
	return nil
}

// sshArgs builds the ssh argument list: our connection options, the target, and
// the single remote command string (parsed by the remote shell, which is why
// the path inside it is shell-quoted).
func sshArgs(server Server, remoteCmd string) []string {
	port := server.Port
	if port == 0 {
		port = 22
	}
	args := []string{"-p", strconv.Itoa(port)}
	args = append(args, remoteSSHOptions...)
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
