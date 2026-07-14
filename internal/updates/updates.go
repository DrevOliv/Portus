// Package updates keeps the device current. Today: in-place system package
// updates via apt — check what's available (for the Settings banner) and run the
// upgrade in the background. It's its own domain, separate from backup jobs, and
// where the app self-updater would later live too.
//
// Deliberately minimal: one upgrade runs at a time and we track only enough
// state (running / result / reboot-required) for the UI to show the button state
// and offer a reboot afterward — no streamed log or progress bar.
package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"portus/internal/sysops"
)

// SystemState is the small live state of the current/last system update.
type SystemState struct {
	Running        bool      `json:"running"`
	Success        bool      `json:"success"`
	Error          string    `json:"error,omitempty"`
	RebootRequired bool      `json:"reboot_required"` // an updated kernel/lib needs a reboot
	EndedAt        time.Time `json:"ended_at,omitzero"`
}

// AppState is the small live state of the current/last app self-update. On
// success the daemon restarts onto the new binary, so the UI observes success as
// the running version changing after it reconnects.
type AppState struct {
	Running bool      `json:"running"`
	Success bool      `json:"success"`
	Error   string    `json:"error,omitempty"`
	EndedAt time.Time `json:"ended_at,omitzero"`
}

// Service performs update operations via the command runner.
type Service struct {
	run         sysops.Runner
	log         *slog.Logger
	version     string // the running app version (baked in via -ldflags)
	manifestURL string // where to check for app releases; "" disables app updates

	// refreshBlocklist keeps the DNS adblock list current as part of the update
	// cycle. It's a closure (wired in main) that no-ops when adblock is disabled
	// or the list is still fresh, so the background loop can call it blindly. nil
	// disables blocklist refreshing.
	refreshBlocklist func(context.Context) error

	mu     sync.Mutex
	system SystemState
	app    AppState

	// Cached availability, refreshed by the background checker (and by manual
	// checks) so the UI can render a badge/banner without triggering slow checks.
	cachedApp       AppInfo
	cachedSystem    []string
	appCheckedAt    time.Time
	systemCheckedAt time.Time
}

// Availability is the cached "is anything to update?" snapshot the UI polls to
// drive the settings badge and the homepage banner.
type Availability struct {
	App             AppInfo   `json:"app"`
	SystemPackages  []string  `json:"system_packages"`
	SystemCount     int       `json:"system_count"`
	AppCheckedAt    time.Time `json:"app_checked_at,omitzero"`
	SystemCheckedAt time.Time `json:"system_checked_at,omitzero"`
}

// New builds a Service. version is the running binary's version; manifestURL is
// the app-release manifest to check (empty disables the app self-updater);
// refreshBlocklist keeps the DNS adblock list current on the update cadence
// (nil disables it).
func New(run sysops.Runner, log *slog.Logger, version, manifestURL string, refreshBlocklist func(context.Context) error) *Service {
	return &Service{
		run:              run,
		log:              log,
		version:          version,
		manifestURL:      manifestURL,
		refreshBlocklist: refreshBlocklist,
		// Seed the cache so the running version is always reported, even before
		// any check and even when app updates aren't configured.
		cachedApp: AppInfo{Configured: manifestURL != "", Current: version},
	}
}

// Version returns the running app version.
func (s *Service) Version() string { return s.version }

// SystemCheck refreshes the package lists and returns the packages that would
// upgrade — read-only, installs nothing. The UI shows the banner when it's
// non-empty.
func (s *Service) SystemCheck(ctx context.Context) ([]string, error) {
	if res := s.run.Run(ctx, "apt-get", "update", "-qq"); !res.Success {
		return nil, fmt.Errorf("refreshing package lists: %s", firstLine(res.Stderr))
	}
	// --simulate prints an "Inst <pkg> ..." line per package that would be
	// installed/upgraded, without touching anything.
	res := s.run.Run(ctx, "apt-get", "--simulate", "upgrade")
	if !res.Success {
		return nil, fmt.Errorf("checking upgrades: %s", firstLine(res.Stderr))
	}
	var pkgs []string
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		if after, ok := strings.CutPrefix(line, "Inst "); ok {
			if name, _, _ := strings.Cut(after, " "); name != "" {
				pkgs = append(pkgs, name)
			}
		}
	}

	s.mu.Lock()
	s.cachedSystem = pkgs
	s.systemCheckedAt = time.Now()
	s.mu.Unlock()
	return pkgs, nil
}

// Availability returns the cached "is anything to update?" snapshot. It's cheap
// (no network/apt) — the background checker keeps it fresh — so the UI can poll
// it to drive the settings badge and homepage banner.
func (s *Service) Availability() Availability {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Availability{
		App:             s.cachedApp,
		SystemPackages:  append([]string(nil), s.cachedSystem...),
		SystemCount:     len(s.cachedSystem),
		AppCheckedAt:    s.appCheckedAt,
		SystemCheckedAt: s.systemCheckedAt,
	}
}

// RunBackgroundChecks periodically refreshes the cached availability so the UI
// can show a badge/banner without triggering slow checks itself. It runs until
// ctx is cancelled (daemon shutdown). Errors (e.g. the box is offline) are
// logged at debug and leave the last known result in place. Launch it with
// `go svc.RunBackgroundChecks(ctx)`.
func (s *Service) RunBackgroundChecks(ctx context.Context) {
	// Let networking settle after boot, but wake immediately on shutdown.
	select {
	case <-ctx.Done():
		return
	case <-time.After(45 * time.Second):
	}
	s.backgroundCheck(ctx, true)

	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.backgroundCheck(ctx, false)
		}
	}
}

// backgroundCheck refreshes the app cache every run (cheap) and the system cache
// at most daily (apt-get update is heavier). `first` forces a system check.
func (s *Service) backgroundCheck(ctx context.Context, first bool) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	if s.manifestURL != "" {
		if _, err := s.AppCheck(cctx); err != nil {
			s.log.Debug("background app-update check failed", "err", err)
		}
	}

	s.mu.Lock()
	systemDue := first || time.Since(s.systemCheckedAt) > 24*time.Hour
	s.mu.Unlock()
	if systemDue {
		if _, err := s.SystemCheck(cctx); err != nil {
			s.log.Debug("background system-update check failed", "err", err)
		}
	}

	// Keeping the adblock list current is part of the update cycle. The closure
	// decides whether anything is due (adblock enabled + list stale), so calling
	// it every cycle is cheap.
	if s.refreshBlocklist != nil {
		if err := s.refreshBlocklist(cctx); err != nil {
			s.log.Debug("background blocklist refresh failed", "err", err)
		}
	}
}

// StartSystemUpgrade runs an apt upgrade in the background (it must outlive the
// HTTP request that started it). It errors if one is already running. `full`
// uses `full-upgrade` (may add/remove packages) instead of the conservative
// `upgrade` (never removes).
func (s *Service) StartSystemUpgrade(full bool) error {
	s.mu.Lock()
	if s.system.Running {
		s.mu.Unlock()
		return fmt.Errorf("an update is already running")
	}
	s.system = SystemState{Running: true}
	s.mu.Unlock()

	go s.runSystemUpgrade(full)
	return nil
}

// SystemStatus returns a snapshot of the current/last system update.
func (s *Service) SystemStatus() SystemState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.system
}

func (s *Service) runSystemUpgrade(full bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	if res := s.run.Run(ctx, "apt-get", "update"); !res.Success {
		s.finish(false, firstLine(res.Stderr))
		return
	}
	action := "upgrade"
	if full {
		action = "full-upgrade"
	}
	// Non-interactive so it can never block on a conffile/service prompt; keep the
	// existing config on conffile changes. `env` sets the var without a shell.
	res := s.run.Run(ctx,
		"env", "DEBIAN_FRONTEND=noninteractive",
		"apt-get", "-y", "-o", "Dpkg::Options::=--force-confold", action)
	if !res.Success {
		s.finish(false, firstLine(res.Stderr))
		return
	}
	s.finish(true, "")
}

func (s *Service) finish(success bool, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.system = SystemState{
		Running: false,
		Success: success,
		Error:   errMsg,
		EndedAt: time.Now(),
	}
	// Debian drops this file when an upgrade needs a reboot to finish.
	if _, err := os.Stat("/run/reboot-required"); err == nil {
		s.system.RebootRequired = true
	}
	s.log.Info("system update finished", "success", success, "reboot_required", s.system.RebootRequired)
}

// -------------------------------------------------------------------------
// App self-update (from a manifest hosted by the project)
// -------------------------------------------------------------------------

// manifest is the JSON the project's website serves describing the latest app
// release.
type manifest struct {
	Version string `json:"version"`
	URL     string `json:"url"`    // download URL for the arm64 binary
	SHA256  string `json:"sha256"` // hex digest of the binary
	Notes   string `json:"notes"`  // optional release notes
}

// AppInfo is what the UI needs to decide whether to show the app-update banner.
type AppInfo struct {
	Configured bool   `json:"configured"` // false when no manifest URL is set
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	Available  bool   `json:"available"`
	Notes      string `json:"notes"`
}

// AppCheck fetches the release manifest and compares it to the running version.
// It's read-only. When no manifest URL is configured it reports Configured=false.
func (s *Service) AppCheck(ctx context.Context) (AppInfo, error) {
	info := AppInfo{Current: s.version}
	if s.manifestURL == "" {
		return info, nil
	}
	info.Configured = true
	m, err := s.fetchManifest(ctx)
	if err != nil {
		return info, err
	}
	info.Latest = m.Version
	info.Notes = m.Notes
	// A different advertised version means "update" — the site controls what it
	// publishes, so we don't need semantic ordering. "dev" builds never prompt.
	info.Available = m.Version != "" && m.Version != s.version && s.version != "dev"

	s.mu.Lock()
	s.cachedApp = info
	s.appCheckedAt = time.Now()
	s.mu.Unlock()
	return info, nil
}

// StartAppUpdate downloads, verifies, and installs the latest app binary in the
// background, then restarts the daemon onto it. Errors if one is already running
// or no manifest URL is configured.
func (s *Service) StartAppUpdate() error {
	if s.manifestURL == "" {
		return fmt.Errorf("app updates are not configured")
	}
	s.mu.Lock()
	if s.app.Running {
		s.mu.Unlock()
		return fmt.Errorf("an app update is already running")
	}
	s.app = AppState{Running: true}
	s.mu.Unlock()

	go s.runAppUpdate()
	return nil
}

// AppStatus returns a snapshot of the current/last app update.
func (s *Service) AppStatus() AppState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.app
}

func (s *Service) runAppUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	if err := s.installLatestApp(ctx); err != nil {
		s.appFinish(false, err.Error())
		s.log.Error("app update failed", "err", err)
		return
	}
	s.appFinish(true, "")
	s.log.Info("app update installed; restarting")
	// Restart onto the new binary. --no-block so this call returns before systemd
	// stops us (avoids the command being killed mid-restart). Restart=always in
	// the unit brings the new process up.
	s.run.Run(ctx, "systemctl", "restart", "--no-block", "portus")
}

// installLatestApp does the download → verify → sanity-check → atomic swap, and
// keeps the previous binary as <path>.prev for a one-step manual rollback.
func (s *Service) installLatestApp(ctx context.Context) error {
	m, err := s.fetchManifest(ctx)
	if err != nil {
		return err
	}
	if m.URL == "" {
		return fmt.Errorf("release manifest has no download URL")
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locating current binary: %w", err)
	}
	// Download beside the target so the final rename is atomic (same filesystem).
	tmp := filepath.Join(filepath.Dir(exe), ".portus.download")
	if err := download(ctx, m.URL, tmp); err != nil {
		return err
	}
	defer os.Remove(tmp) // no-op once renamed into place

	if m.SHA256 != "" {
		sum, err := sha256File(tmp)
		if err != nil {
			return err
		}
		if !strings.EqualFold(sum, m.SHA256) {
			return fmt.Errorf("checksum mismatch — download may be corrupt or tampered")
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return fmt.Errorf("preparing binary: %w", err)
	}
	// Sanity: the new binary must at least run and report its version, so we never
	// install something that can't start.
	if res := s.run.Run(ctx, tmp, "--version"); !res.Success {
		return fmt.Errorf("downloaded binary did not run")
	}

	_ = copyFile(exe, exe+".prev") // best-effort rollback copy
	if err := os.Rename(tmp, exe); err != nil {
		return fmt.Errorf("installing new binary: %w", err)
	}
	return nil
}

func (s *Service) appFinish(success bool, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.app = AppState{Running: false, Success: success, Error: errMsg, EndedAt: time.Now()}
}

// fetchManifest GETs and decodes the release manifest.
func (s *Service) fetchManifest(ctx context.Context) (manifest, error) {
	var m manifest
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.manifestURL, nil)
	if err != nil {
		return m, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return m, fmt.Errorf("fetching release info: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return m, fmt.Errorf("release info returned %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&m); err != nil {
		return m, fmt.Errorf("parsing release info: %w", err)
	}
	return m, nil
}

// download streams url to path (truncating any existing file).
func download(ctx context.Context, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("downloading update: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned %s", resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, resp.Body); err != nil {
		return fmt.Errorf("saving update: %w", err)
	}
	return nil
}

// sha256File returns the hex-encoded SHA-256 of a file.
func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// copyFile copies src to dst, preserving 0755.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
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
