package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store owns the live Config: it guards concurrent access and persists every
// change to disk atomically. Construct it with Load.
type Store struct {
	mu   sync.RWMutex
	cfg  Config
	path string
}

// Load reads the config document at path. If the file doesn't exist yet (first
// boot), it starts from Defaults() and writes them out, so the on-disk file
// always exists after Load succeeds.
func Load(path string) (*Store, error) {
	s := &Store{path: path, cfg: Defaults()}

	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		// First run: persist the defaults so the file exists going forward.
		if err := s.write(s.cfg); err != nil {
			return nil, fmt.Errorf("writing initial config: %w", err)
		}
		return s, nil
	case err != nil:
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}

	if err := json.Unmarshal(data, &s.cfg); err != nil {
		return nil, fmt.Errorf("parsing config %s: %w", path, err)
	}
	return s, nil
}

// Get returns a copy of the current config. It's a value (not a pointer), so
// callers can read it freely without holding a lock or risking mutation of the
// stored state.
//
// Note: this is a shallow copy. It's a true snapshot today because Config holds
// only value fields; if slices/maps are added later, this must copy them too.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Update applies mutate to a copy of the config, persists it, and only then
// swaps it in as the live value. If the write fails, the in-memory state is
// left unchanged — so disk and memory never disagree.
//
// Typical use:
//
//	cfg, err := store.Update(func(c *config.Config) {
//		c.Wifi.UpstreamIface = "wlan1"
//	})
func (s *Store) Update(mutate func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.cfg // copy
	mutate(&next)

	if err := s.write(next); err != nil {
		return s.cfg, fmt.Errorf("persisting config: %w", err)
	}
	s.cfg = next
	return next, nil
}

// write serializes cfg and replaces the file atomically: it writes to a temp
// file in the same directory, flushes it, then renames it over the target.
// rename(2) on the same filesystem is atomic, so a reader (or a crash) never
// sees a half-written config — it sees either the old file or the new one.
func (s *Store) write(cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	// If anything below fails before the rename, don't leave the temp behind.
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil { // flush to disk before rename
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}
