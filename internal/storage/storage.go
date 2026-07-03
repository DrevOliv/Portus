// Package storage backs the "pick a folder" side of a backup: it lists the
// drives attached to the Pi, browses folders on the local filesystem (to choose
// a source), and browses/creates folders on the destination SSH server (to
// choose where a backup lands). It is read-only apart from creating a remote
// folder on request.
//
// Everything that shells out (lsblk, ssh) goes through sysops.Runner, so it's
// faked in dev/tests; local browsing reads the filesystem directly.
package storage

import (
	"path/filepath"
	"sort"

	"portus/internal/sysops"
)

// Entry is one item in a folder listing.
type Entry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`   // absolute path (local) or server path (remote)
	IsDir bool   `json:"is_dir"` // directories are navigable; files are leaves
}

// Listing is the contents of a folder plus where to go "up".
type Listing struct {
	Path    string  `json:"path"`   // the folder being listed
	Parent  string  `json:"parent"` // parent folder, "" when already at the root
	Entries []Entry `json:"entries"`
}

// Server is the destination SSH endpoint to browse. It mirrors the server in
// the rsync settings; the API layer maps the config type onto it.
type Server struct {
	Host string
	User string
	Port int // 0 => ssh default (22)
}

// Drive is an attached block device (or partition) as reported by lsblk.
type Drive struct {
	Name       string `json:"name"`       // e.g. "sda1"
	Path       string `json:"path"`       // e.g. "/dev/sda1"
	Size       string `json:"size"`       // human-readable, e.g. "465.8G"
	FSType     string `json:"fstype"`     // filesystem, e.g. "ext4" ("" = none)
	Label      string `json:"label"`      // volume label, if any
	Mountpoint string `json:"mountpoint"` // where it's mounted, "" if not mounted
}

// SSHIdentity supplies the ssh -i/-o options used to authenticate to the backup
// server (the daemon's own key + known_hosts). *sshkey.Manager satisfies it; a
// nil identity (tests) just omits those options.
type SSHIdentity interface {
	SSHOptions() []string
}

// Service performs storage operations via the command runner.
type Service struct {
	run       sysops.Runner
	mountBase string      // where drives are mounted (see DefaultMountBase)
	identity  SSHIdentity // ssh identity for reaching the backup server; may be nil
}

// New builds a Service. An empty mountBase falls back to DefaultMountBase; dev
// passes a temp dir so mounting works off the Pi. identity carries the ssh key
// used for remote browsing/testing; pass nil to use none.
func New(run sysops.Runner, mountBase string, identity SSHIdentity) *Service {
	if mountBase == "" {
		mountBase = DefaultMountBase
	}
	return &Service{run: run, mountBase: mountBase, identity: identity}
}

// sortEntries orders a listing directories-first, then case-insensitively by
// name — the natural order for a folder picker.
func sortEntries(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir // dirs before files
		}
		return lessFold(entries[i].Name, entries[j].Name)
	})
}

// parentOf returns the parent of an absolute local path, or "" if it's already
// the filesystem root.
func parentOf(path string) string {
	if path == "/" {
		return ""
	}
	return filepath.Dir(path)
}
