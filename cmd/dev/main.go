// Command dev runs the full HTTP server on your development machine, backed by
// fakes instead of the real system (fake NetworkManager, a runner that writes
// rendered configs to a temp dir). It has the same shape as the production
// composition root in cmd/portus — only the dependencies differ.
//
// Run it with:
//
//	go run ./cmd/dev
//
// Config + rendered files go under $TMPDIR; delete them to reset to first-boot.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"portus/internal/api"
	"portus/internal/apnet"
	"portus/internal/config"
	"portus/internal/jobs"
	"portus/internal/sshkey"
	"portus/internal/storage"
	"portus/internal/sysops"
	"portus/internal/system"
	"portus/internal/tailscale"
	"portus/internal/updates"
	"portus/internal/wifi"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// --- wiring: build FAKE dependencies ---
	dataPath := filepath.Join(os.TempDir(), "portus-dev.json")
	store, err := config.Load(dataPath)
	if err != nil {
		return err
	}
	log.Info("dev config file", "path", dataPath, "hint", "delete to re-run setup")

	fakeWifi := wifi.NewFakeBackend()

	// A runner that "succeeds" at every command, writing rendered configs to a
	// temp dir instead of /etc; same fake NM backend for the managed toggle.
	etcDir := filepath.Join(os.TempDir(), "portus-etc")
	fakeRunner := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	ap := apnet.NewManager(fakeRunner, fakeWifi, apnet.PathsUnder(etcDir), log)
	log.Info("dev AP config dir", "path", etcDir)

	sys := system.New(fakeRunner, "admin", log)
	ts := tailscale.NewFakeBackend()

	// Real ssh key manager (throwaway temp dir) so the "public key" the UI shows
	// is a genuine, if disposable, key. Remote browse/rsync still use fakes.
	sshKeys := sshkey.New(sysops.Exec{}, filepath.Join(os.TempDir(), "portus-ssh"))
	if err := sshKeys.Ensure(ctx); err != nil {
		log.Error("generating dev ssh key failed", "err", err)
	}

	// A separate fake runner for jobs that emits synthetic rsync progress lines
	// with a small delay, so a dev backup visibly moves and can be cancelled.
	jobRunner := &sysops.FakeRunner{
		Result:      sysops.Result{Success: true},
		StreamDelay: 400 * time.Millisecond,
		StreamLines: []string{
			"          0   0%    0.00kB/s    0:00:00",
			"  4,194,304  25%   40.00MB/s    0:00:03",
			" 12,582,912  60%   38.00MB/s    0:00:02",
			" 20,971,520  95%   39.00MB/s    0:00:01",
			" 22,020,096 100%   39.00MB/s    0:00:00 (xfr#3, to-chk=0/3)",
		},
	}
	jobMgr := jobs.NewManager(ctx, jobRunner, func() jobs.Settings {
		rs := store.Get().Rsync
		return jobs.Settings{
			Flags:      rs.Flags,
			BwLimit:    rs.BwLimit,
			Server:     jobs.Server{Host: rs.Server.Host, User: rs.Server.User, Port: rs.Server.Port},
			SSHOptions: sshKeys.SSHOptions(),
		}
	}, log)

	// Storage with a fake runner: canned lsblk/ssh output, and a temp mount base
	// so mounting "works" off the Pi. Local folder browsing hits the real fs.
	storageRunner := &sysops.FakeRunner{
		Result: sysops.Result{Success: true},
		ResultFor: map[string]sysops.Result{
			"lsblk": {Success: true, Stdout: `{"blockdevices":[
			  {"name":"sda","path":"/dev/sda","size":"465.8G","fstype":null,"label":null,"mountpoint":null,
			    "children":[{"name":"sda1","path":"/dev/sda1","size":"465.8G","fstype":"ext4","label":"SanDisk","mountpoint":"/mnt/sda1"}]},
			  {"name":"sdb","path":"/dev/sdb","size":"32G","fstype":"vfat","label":"USB-KEY","mountpoint":null}
			]}`},
			"ssh": {Success: true, Stdout: "backups/\nphotos/\narchive/\nnotes.txt\n"},
		},
	}
	storageSvc := storage.New(storageRunner, filepath.Join(os.TempDir(), "portus-mnt"), sshKeys)

	// Updates with fake commands (apt/systemctl no-op). Set PORTUS_UPDATE_URL to a
	// test manifest to exercise the app-update banner in dev.
	updSvc := updates.New(fakeRunner, log, "dev", os.Getenv("PORTUS_UPDATE_URL"))
	go updSvc.RunBackgroundChecks(ctx)

	srv := api.New(log, store, fakeWifi, ap, sys, ts, jobMgr, storageSvc, sshKeys, updSvc)

	// --- boot reconcile, same as prod ---
	reconcileCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := fakeWifi.EnsureWirelessEnabled(reconcileCtx); err != nil {
		log.Error("enabling wifi failed", "err", err)
	}
	if err := ap.Reconcile(reconcileCtx, store.Get()); err != nil {
		log.Error("dev reconcile failed", "err", err)
	}
	cancel()

	log.Info("dev server (fake NetworkManager) starting")
	log.Info("try: curl -s localhost:8080/api/setup/status | jq")
	return api.Serve(ctx, log, ":8080", srv)
}
