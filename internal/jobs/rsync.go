package jobs

import (
	"fmt"
	"strconv"
	"strings"
)

// DefaultFlags is the standard rsync flag set a new rsync job starts with. Edit
// this to change the defaults for future jobs (existing jobs keep their stored
// flags). Pro mode can override these per job, including removing them. These
// come from a known-good invocation:
//
//	-a                             archive (recursive, preserve metadata)
//	--info=progress2,name0,stats2  overall %-progress, no per-file names, end stats
//	--outbuf=L                     line-buffer output so progress streams live
//	--no-inc-recursive             scan everything up front (accurate progress2 total)
//	--partial-dir=.rsync-partial   keep partial files so an interrupted run resumes
//	--mkpath                       create the destination path if it doesn't exist
//	--timeout=30                   abort if the link stalls for 30s
//
// Progress parsing relies on progress2 being present in --info; drop it in pro
// mode and the progress bar simply stops updating (the transfer still runs).
var DefaultFlags = []string{
	"-a",
	"--info=progress2,name0,stats2",
	"--outbuf=L",
	"--no-inc-recursive",
	"--partial-dir=.rsync-partial",
	"--mkpath",
	"--timeout=30",
}

// DefaultSSHOptions are the ssh -o options the builder puts in the -e transport,
// tuned to survive flaky links: no compression (rsync's -z would be redundant
// and CPU-heavy on a Pi), frequent keepalives so a dropped link is noticed
// fast, and a bounded connect timeout. Edit here to change the transport.
var DefaultSSHOptions = []string{
	"-o", "BatchMode=yes", // unattended: fail instead of prompting for a password
	"-o", "Compression=no",
	"-o", "ServerAliveInterval=5",
	"-o", "ServerAliveCountMax=3",
	"-o", "ConnectTimeout=15",
	"-o", "TCPKeepAlive=yes",
}

// reservedFlags may not be set in a job's flags: -e / --rsh carry the SSH
// transport, which the builder owns (so the port stays a clean per-job field).
// Everything else, including --info, is the user's to set.
var reservedFlags = map[string]bool{
	"-e":    true,
	"--rsh": true,
}

// ValidateFlags checks that every flag is well-formed before a job is saved or
// run. It is deliberately structural (not an allow-list) so new rsync flags
// work without code changes: each flag must be non-empty, start with "-",
// contain no whitespace (a space means two flags were run together), and not
// collide with the flags the builder manages itself.
func ValidateFlags(flags []string) error {
	for _, f := range flags {
		if f == "" {
			return fmt.Errorf("empty flag")
		}
		if !strings.HasPrefix(f, "-") {
			return fmt.Errorf("flag %q must start with '-'", f)
		}
		if strings.ContainsAny(f, " \t") {
			return fmt.Errorf("flag %q must not contain spaces; pass each flag separately", f)
		}
		key := f
		if i := strings.IndexByte(f, '='); i >= 0 {
			key = f[:i] // --info=progress2 -> --info
		}
		if reservedFlags[key] {
			return fmt.Errorf("flag %q is set automatically and can't be overridden", key)
		}
	}
	return nil
}

// rsyncSpec builds the command for an rsync-over-SSH job from the job (source +
// destination folder) and the global rsync settings (flags, bwlimit, server),
// and attaches the rsync progress parser.
func rsyncSpec(j Job, set Settings) (Spec, error) {
	flags := effectiveFlags(set)
	if err := ValidateFlags(flags); err != nil {
		return Spec{}, err
	}
	if !set.Server.configured() {
		return Spec{}, fmt.Errorf("no destination server configured in rsync settings")
	}
	return Spec{Program: "rsync", Args: rsyncArgs(j, set, flags), Progress: parseProgress}, nil
}

// effectiveFlags is the flag set actually used: the configured settings flags,
// or DefaultFlags when none are configured.
func effectiveFlags(set Settings) []string {
	if len(set.Flags) > 0 {
		return set.Flags
	}
	return DefaultFlags
}

// rsyncArgs assembles the rsync argument list: the configured flags, an optional
// bandwidth cap, the SSH transport, then source and destination.
//
// rsync doesn't do networking itself — to reach a remote host it runs a "remote
// shell" and starts rsync on the far side through it; -e sets that shell to ssh
// (with the tuned -o options from DefaultSSHOptions). The source gets a trailing
// slash so its *contents* are copied into the destination directory (rsync's
// dir-vs-contents rule). Nothing here goes through a shell — sysops runs argv
// directly — so paths and the ssh string are literal data, not a
// shell-injection surface.
func rsyncArgs(j Job, set Settings, flags []string) []string {
	args := make([]string, 0, len(flags)+len(DefaultSSHOptions)+8)
	args = append(args, flags...)
	if set.BwLimit != "" {
		args = append(args, "--bwlimit="+set.BwLimit)
	}

	port := set.Server.Port
	if port == 0 {
		port = 22
	}
	// Build the remote-shell string piecewise so it reads "ssh -p N <identity>
	// <tuned options>" with single spaces regardless of whether an identity is
	// configured. The identity (key + known_hosts) makes rsync authenticate as
	// Portus; without it ssh would fall back to defaults and be denied.
	rsh := []string{"ssh", "-p", strconv.Itoa(port)}
	rsh = append(rsh, set.SSHOptions...)
	rsh = append(rsh, DefaultSSHOptions...)
	args = append(args, "-e", strings.Join(rsh, " "))

	src := strings.TrimRight(j.Source, "/") + "/"
	dst := fmt.Sprintf("%s@%s:%s", set.Server.User, set.Server.Host, j.DestPath)
	args = append(args, src, dst)
	return args
}

// parseProgress extracts the transfer position from an rsync --info=progress2
// line, e.g. "  1,234,567  45%  110.20MB/s    0:00:12". It returns ok=false for
// any line that isn't a progress line (file names, blank lines, the summary).
func parseProgress(line string) (Progress, bool) {
	f := strings.Fields(line)
	if len(f) < 3 || !strings.HasSuffix(f[1], "%") {
		return Progress{}, false
	}
	pct, err := strconv.Atoi(strings.TrimSuffix(f[1], "%"))
	if err != nil {
		return Progress{}, false
	}
	bytes, err := strconv.ParseInt(strings.ReplaceAll(f[0], ",", ""), 10, 64)
	if err != nil {
		return Progress{}, false
	}
	return Progress{Percent: pct, Bytes: bytes, Speed: f[2]}, true
}
