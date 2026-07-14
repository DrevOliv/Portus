package apnet

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// blocklistURL is HaGeZi's "Normal" DNS blocklist in dnsmasq format: ~161k
// domains covering ads, tracking, telemetry, phishing and malware, curated with
// a low false-positive philosophy. The file is already valid dnsmasq config
// (lines of `local=/domain/` returning NXDOMAIN, plus `#` comments), so dnsmasq
// loads it directly via conf-file and we do no parsing. jsdelivr's @latest
// tracks the repo's main branch, which HaGeZi rebuilds daily.
const blocklistURL = "https://cdn.jsdelivr.net/gh/hagezi/dns-blocklists@latest/dnsmasq/multi.txt"

// maxBlocklistBytes caps the download so an unexpected redirect can't fill the
// disk. The Normal list is a few MB today; 64 MB is generous headroom.
const maxBlocklistBytes = 64 << 20

// SetAdblock turns DNS adblocking on or off. It re-renders only the dnsmasq
// drop-in and restarts dnsmasq — hostapd and the client associations are left
// untouched, so toggling filtering never drops anyone off the hotspot. When
// enabling, it downloads the blocklist first if we don't already have one.
func (m *Manager) SetAdblock(ctx context.Context, apIface string, enabled bool) error {
	if apIface == "" {
		return fmt.Errorf("no AP interface configured")
	}
	if enabled && !m.blocklistPresent() {
		if err := m.downloadBlocklist(ctx); err != nil {
			return fmt.Errorf("downloading blocklist: %w", err)
		}
	}
	if err := m.applyDnsmasq(ctx, apIface, enabled); err != nil {
		return err
	}
	m.log.Info("adblock applied", "enabled", enabled)
	return nil
}

// RefreshBlocklist re-downloads the blocklist and reloads dnsmasq. The update
// checker calls this on its schedule (only while adblock is enabled), so
// filtering stays current as HaGeZi rebuilds the list. It re-renders the dnsmasq
// drop-in with adblock on rather than doing a bare restart: that way it also
// heals the case where adblock was enabled at a boot when the list happened to
// be missing (so the conf-file line was omitted) — now that the file exists, the
// re-render wires it in. dnsmasq only reads conf-file at (re)start, so the
// restart inside applyDnsmasq is what actually loads the fresh list.
func (m *Manager) RefreshBlocklist(ctx context.Context, apIface string) error {
	if err := m.downloadBlocklist(ctx); err != nil {
		return err
	}
	if err := m.applyDnsmasq(ctx, apIface, true); err != nil {
		return fmt.Errorf("reloading dnsmasq after blocklist refresh: %w", err)
	}
	m.log.Info("blocklist refreshed")
	return nil
}

// BlocklistAge returns how long ago the blocklist was last written and whether
// it exists at all. The update checker uses it to skip re-downloading a list
// that's still fresh.
func (m *Manager) BlocklistAge() (time.Duration, bool) {
	fi, err := os.Stat(m.paths.Blocklist)
	if err != nil {
		return 0, false
	}
	return time.Since(fi.ModTime()), true
}

// applyDnsmasq re-renders the dnsmasq drop-in for apIface — adding the blocklist
// conf-file only when adblock is on and the list is actually present, so a
// missing/failed download can never leave dnsmasq pointing at a file that isn't
// there — then restarts dnsmasq. Shared by ApplyAP and SetAdblock.
func (m *Manager) applyDnsmasq(ctx context.Context, apIface string, adblock bool) error {
	blocklist := ""
	if adblock && m.blocklistPresent() {
		blocklist = m.paths.Blocklist
	}
	if err := writeFile(m.paths.DnsmasqConf, renderDnsmasq(apIface, blocklist)); err != nil {
		return fmt.Errorf("writing dnsmasq config: %w", err)
	}
	if err := m.restartAndVerify(ctx, "dnsmasq"); err != nil {
		return fmt.Errorf("dnsmasq did not come up: %w", err)
	}
	return nil
}

// blocklistPresent reports whether we have a non-empty blocklist on disk.
func (m *Manager) blocklistPresent() bool {
	fi, err := os.Stat(m.paths.Blocklist)
	return err == nil && fi.Size() > 0
}

// downloadBlocklist fetches the current blocklist to a temp file, sanity-checks
// it, then atomically renames it into place — so a failed or truncated download
// never replaces a good list, and dnsmasq never sees a half-written file.
func (m *Manager) downloadBlocklist(ctx context.Context) error {
	dir := filepath.Dir(m.paths.Blocklist)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, blocklistURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetching blocklist: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("blocklist download returned %s", resp.Status)
	}

	tmp, err := os.CreateTemp(dir, ".blocklist-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once renamed into place

	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxBlocklistBytes))
	if err != nil {
		tmp.Close()
		return fmt.Errorf("saving blocklist: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// A real list is large and full of `local=/` directives; a tiny or non-matching
	// body means the mirror served an error page, so keep the old file instead of
	// feeding dnsmasq garbage that would stop it from starting.
	if n < 1024 {
		return fmt.Errorf("blocklist download too small (%d bytes) — keeping existing list", n)
	}
	if err := validateBlocklist(tmpName); err != nil {
		return err
	}
	return os.Rename(tmpName, m.paths.Blocklist)
}

// validateBlocklist checks the file looks like a dnsmasq blocklist by finding a
// `local=/` directive near the top (HaGeZi's ~12 header-comment lines precede
// the first entry, well within this window).
func validateBlocklist(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 16<<10)
	n, _ := f.Read(buf)
	if !strings.Contains(string(buf[:n]), "local=/") {
		return fmt.Errorf("downloaded file is not a dnsmasq blocklist")
	}
	return nil
}
