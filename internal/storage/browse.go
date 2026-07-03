package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// maxEntries caps how many items a single listing returns, so a folder with a
// huge number of files can't produce an unbounded response. Directories are
// kept preferentially since this is primarily a folder picker.
const maxEntries = 2000

// Browse lists the contents of a local folder. path must be absolute; an empty
// path defaults to the filesystem root. Directories are resolved through
// symlinks (so mounted drives under /media or /mnt are navigable) and sorted
// first. The result is capped at maxEntries.
func (s *Service) Browse(path string) (*Listing, error) {
	if path == "" {
		path = "/"
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("path must be absolute")
	}
	path = filepath.Clean(path)

	des, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(des))
	for _, de := range des {
		full := filepath.Join(path, de.Name())
		isDir := de.IsDir()
		// A symlink reports IsDir()==false; stat it so a symlinked directory
		// (common for auto-mounted drives) is still shown as navigable.
		if de.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(full); err == nil {
				isDir = info.IsDir()
			}
		}
		entries = append(entries, Entry{Name: de.Name(), Path: full, IsDir: isDir})
	}

	sortEntries(entries)
	if len(entries) > maxEntries {
		entries = entries[:maxEntries]
	}
	return &Listing{Path: path, Parent: parentOf(path), Entries: entries}, nil
}

// lessFold reports whether a sorts before b, case-insensitively.
func lessFold(a, b string) bool {
	return strings.ToLower(a) < strings.ToLower(b)
}
