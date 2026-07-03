package jobs

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"portus/internal/sysops"
)

// configuredServer is a settings provider with a usable destination server.
func configuredServer() Settings {
	return Settings{Server: Server{Host: "nas", User: "bob"}}
}

// newTestManager builds a manager whose worker is torn down when the test ends.
func newTestManager(t *testing.T, runner sysops.Runner, settings func() Settings) *Manager {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewManager(ctx, runner, settings, log)
}

// waitState polls until the job reaches want, failing the test on timeout.
func waitState(t *testing.T, m *Manager, id string, want RunState) *Job {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j, ok := m.Get(id)
		if !ok {
			t.Fatalf("job %s no longer exists", id)
		}
		if j.State == want {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	j, _ := m.Get(id)
	t.Fatalf("job %s: state = %q (err %q), want %q", id, j.State, j.Error, want)
	return nil
}

func TestManagerRunSucceeds(t *testing.T) {
	runner := &sysops.FakeRunner{
		Result:      sysops.Result{Success: true},
		StreamLines: []string{"  1,000  50%  1.00MB/s  0:00:01"},
	}
	m := newTestManager(t, runner, configuredServer)

	job, err := m.Create(CreateInput{Source: "/mnt/x", DestPath: "/backups/x"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got := waitState(t, m, job.ID, StateSucceeded)
	if got.Progress.Percent != 100 {
		t.Errorf("progress = %d%%, want 100%%", got.Progress.Percent)
	}
	if len(got.Log) == 0 {
		t.Errorf("expected captured log lines")
	}
}

func TestManagerFailsWithoutServer(t *testing.T) {
	runner := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	m := newTestManager(t, runner, func() Settings { return Settings{} }) // no server

	job, _ := m.Create(CreateInput{Source: "/mnt/x", DestPath: "/backups/x"})
	got := waitState(t, m, job.ID, StateFailed)
	if !strings.Contains(got.Error, "server") {
		t.Errorf("error = %q, want it to mention the server", got.Error)
	}
}

func TestManagerCreateValidates(t *testing.T) {
	m := newTestManager(t, &sysops.FakeRunner{}, configuredServer)
	if _, err := m.Create(CreateInput{Source: "", DestPath: "/b"}); err == nil {
		t.Error("empty source: want error")
	}
	if _, err := m.Create(CreateInput{Source: "relative/path", DestPath: "/b"}); err == nil {
		t.Error("relative source: want error")
	}
	if _, err := m.Create(CreateInput{Source: "/a", DestPath: "relative"}); err == nil {
		t.Error("relative dest: want error")
	}
}

func TestManagerCancelRunning(t *testing.T) {
	// A slow stream keeps the job running long enough to cancel it.
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = "  1,000  10%  1.00MB/s  0:00:10"
	}
	runner := &sysops.FakeRunner{
		Result:      sysops.Result{Success: true},
		StreamDelay: 50 * time.Millisecond,
		StreamLines: lines,
	}
	m := newTestManager(t, runner, configuredServer)

	job, _ := m.Create(CreateInput{Source: "/mnt/x", DestPath: "/backups/x"})
	waitState(t, m, job.ID, StateRunning)
	if err := m.Cancel(job.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	waitState(t, m, job.ID, StateCancelled)
}

func TestManagerRetry(t *testing.T) {
	runner := &sysops.FakeRunner{Result: sysops.Result{Success: false, Stderr: "boom"}}
	m := newTestManager(t, runner, configuredServer)

	job, _ := m.Create(CreateInput{Source: "/mnt/x", DestPath: "/backups/x"})
	got := waitState(t, m, job.ID, StateFailed)
	if got.Error != "boom" {
		t.Errorf("error = %q, want boom", got.Error)
	}

	retried, err := m.Retry(job.ID)
	if err != nil {
		t.Fatalf("Retry: %v", err)
	}
	if retried.State != StateQueued && retried.State != StateRunning {
		t.Errorf("after retry state = %q, want queued/running", retried.State)
	}
	waitState(t, m, job.ID, StateFailed) // fails again with the same fake
}

func TestManagerRemoveRefusesActive(t *testing.T) {
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = "  1,000  10%  1.00MB/s  0:00:10"
	}
	runner := &sysops.FakeRunner{
		Result:      sysops.Result{Success: true},
		StreamDelay: 50 * time.Millisecond,
		StreamLines: lines,
	}
	m := newTestManager(t, runner, configuredServer)

	job, _ := m.Create(CreateInput{Source: "/mnt/x", DestPath: "/backups/x"})
	waitState(t, m, job.ID, StateRunning)
	if err := m.Remove(job.ID); err != ErrActive {
		t.Errorf("Remove while running = %v, want ErrActive", err)
	}

	if err := m.Cancel(job.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	waitState(t, m, job.ID, StateCancelled)
	if err := m.Remove(job.ID); err != nil {
		t.Fatalf("Remove after cancel: %v", err)
	}
	if _, ok := m.Get(job.ID); ok {
		t.Error("job still present after Remove")
	}
}

func TestManagerRunsOneAtATime(t *testing.T) {
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = "  1,000  10%  1.00MB/s  0:00:10"
	}
	runner := &sysops.FakeRunner{
		Result:      sysops.Result{Success: true},
		StreamDelay: 50 * time.Millisecond,
		StreamLines: lines,
	}
	m := newTestManager(t, runner, configuredServer)

	a, _ := m.Create(CreateInput{Source: "/mnt/a", DestPath: "/b/a"})
	b, _ := m.Create(CreateInput{Source: "/mnt/b", DestPath: "/b/b"})

	// While A runs, B must be waiting its turn — the worker runs one at a time.
	waitState(t, m, a.ID, StateRunning)
	jb, _ := m.Get(b.ID)
	if jb.State != StateQueued {
		t.Fatalf("job B state = %q while A runs, want queued", jb.State)
	}

	// Both eventually complete.
	waitState(t, m, a.ID, StateSucceeded)
	waitState(t, m, b.ID, StateSucceeded)
}
