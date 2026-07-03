package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"portus/internal/sysops"
)

// Errors returned by the manager's lifecycle methods.
var (
	ErrNotFound  = errors.New("job not found")
	ErrActive    = errors.New("job is still running; cancel it first")
	ErrNotActive = errors.New("job is not running")
)

// maxLogLines caps a job's retained output so a long transfer can't grow memory
// without bound; the oldest lines are dropped.
const maxLogLines = 200

// Manager owns every job's in-memory state and runs them one at a time through
// a single worker goroutine fed by a FIFO queue. Jobs are not persisted; the
// settings that shape them come from the injected provider, read fresh at the
// start of each run.
type Manager struct {
	runner   sysops.Runner
	settings func() Settings
	log      *slog.Logger

	// nicePrefix wraps a job's command with nice/ionice (whichever exist) so the
	// kernel deprioritizes a running backup relative to the webserver and the
	// router's traffic when the Pi is CPU- or disk-contended. Detected once at
	// startup; empty means run the command directly.
	nicePrefix []string

	mu      sync.Mutex
	cond    *sync.Cond                    // signalled when a job is enqueued or on shutdown
	jobs    map[string]*Job               // every known job, live state included
	queue   []string                      // job ids waiting for the worker, in order
	cancels map[string]context.CancelFunc // cancel funcs for running jobs
	baseCtx context.Context               // cancelled on daemon shutdown; parents every run
}

// NewManager starts the worker and returns a ready manager. ctx bounds the
// worker and every run: cancelling it (daemon shutdown) stops the running job
// and drains the worker. settings supplies the global rsync settings on demand.
func NewManager(ctx context.Context, runner sysops.Runner, settings func() Settings, log *slog.Logger) *Manager {
	m := &Manager{
		runner:   runner,
		settings: settings,
		log:      log,
		jobs:     map[string]*Job{},
		cancels:  map[string]context.CancelFunc{},
		baseCtx:  ctx,
	}
	m.nicePrefix = detectNicePrefix()
	m.cond = sync.NewCond(&m.mu)
	go m.worker()
	// Wake the worker on shutdown so it can notice baseCtx and exit its Wait.
	go func() {
		<-ctx.Done()
		m.mu.Lock()
		m.cond.Broadcast()
		m.mu.Unlock()
	}()
	return m
}

// CreateInput is the definition of a new job.
type CreateInput struct {
	Name     string // optional label for the list
	Source   string // absolute path on the Pi
	DestPath string // absolute folder on the configured server
}

// Create validates the input, adds the job, and queues it to run. Creating a
// job starts it — a job runs exactly once. It returns a snapshot of the new job.
func (m *Manager) Create(in CreateInput) (*Job, error) {
	src := strings.TrimSpace(in.Source)
	dst := strings.TrimSpace(in.DestPath)
	if err := validatePath("source", src); err != nil {
		return nil, err
	}
	if err := validatePath("destination folder", dst); err != nil {
		return nil, err
	}

	j := &Job{
		ID:        newID(),
		Name:      strings.TrimSpace(in.Name),
		Type:      TypeRsync,
		Source:    src,
		DestPath:  dst,
		State:     StateQueued,
		CreatedAt: time.Now(),
	}
	m.mu.Lock()
	m.jobs[j.ID] = j
	m.enqueue(j.ID)
	snap := j.clone() // snapshot under the lock; the worker may start mutating j at once
	m.mu.Unlock()
	return snap, nil
}

// List returns a snapshot of every job, oldest first.
func (m *Manager) List() []*Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Job, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j.clone())
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt.Before(out[b].CreatedAt) })
	return out
}

// Get returns a snapshot of one job.
func (m *Manager) Get(id string) (*Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	return j.clone(), ok
}

// Retry re-queues a finished (or cancelled) job to run again, clearing its
// previous progress and log. It refuses while the job is still active.
func (m *Manager) Retry(id string) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, ErrNotFound
	}
	if j.State.active() {
		return nil, ErrActive
	}
	j.State = StateQueued
	j.Progress = Progress{}
	j.Log = nil
	j.Error = ""
	j.ExitCode = 0
	j.StartedAt = time.Time{}
	j.EndedAt = time.Time{}
	m.enqueue(id)
	return j.clone(), nil
}

// Cancel stops a running job (killing its process) or drops a queued one. It
// returns ErrNotActive for a job that has already finished.
func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	switch j.State {
	case StateRunning:
		// The worker finalizes the state to cancelled once the process dies.
		if cancel := m.cancels[id]; cancel != nil {
			cancel()
		}
		return nil
	case StateQueued:
		j.State = StateCancelled
		j.Error = "cancelled"
		j.EndedAt = time.Now()
		m.dequeue(id)
		return nil
	default:
		return ErrNotActive
	}
}

// Remove deletes a finished job from the list. It refuses while the job is
// still active — cancel it first.
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if j.State.active() {
		return ErrActive
	}
	delete(m.jobs, id)
	return nil
}

// enqueue appends id to the run queue and wakes the worker. Caller holds m.mu.
func (m *Manager) enqueue(id string) {
	m.queue = append(m.queue, id)
	m.cond.Signal()
}

// dequeue removes id from the run queue if present. Caller holds m.mu.
func (m *Manager) dequeue(id string) {
	for i, q := range m.queue {
		if q == id {
			m.queue = append(m.queue[:i], m.queue[i+1:]...)
			return
		}
	}
}

// worker runs queued jobs one at a time until baseCtx is cancelled.
func (m *Manager) worker() {
	for {
		m.mu.Lock()
		for len(m.queue) == 0 && m.baseCtx.Err() == nil {
			m.cond.Wait()
		}
		if m.baseCtx.Err() != nil {
			m.mu.Unlock()
			return
		}
		id := m.queue[0]
		m.queue = m.queue[1:]

		j, ok := m.jobs[id]
		if !ok || j.State != StateQueued {
			m.mu.Unlock() // removed or cancelled while it waited
			continue
		}
		runCtx, cancel := context.WithCancel(m.baseCtx)
		m.cancels[id] = cancel
		j.State = StateRunning
		j.StartedAt = time.Now()
		def := *j // copy the definition fields to build the command outside the lock
		m.mu.Unlock()

		m.execute(runCtx, def)

		m.mu.Lock()
		cancel()
		delete(m.cancels, id)
		m.mu.Unlock()
	}
}

// execute builds the job's command from the current settings, streams its
// output into the job's live state, and records the final outcome. It recovers
// from any panic so a bug while running a job can never take down the daemon
// (and the webserver) — the job just fails.
func (m *Manager) execute(ctx context.Context, def Job) {
	defer func() {
		if r := recover(); r != nil {
			m.log.Error("job panicked", "job", def.ID, "panic", r)
			m.finish(def.ID, StateFailed, fmt.Sprintf("internal error: %v", r), 0)
		}
	}()

	spec, err := buildSpec(def, m.settings())
	if err != nil {
		m.finish(def.ID, StateFailed, err.Error(), 0)
		return
	}

	program, args := m.command(spec)
	res := m.runner.RunStream(ctx, func(line string) {
		m.mu.Lock()
		if j, ok := m.jobs[def.ID]; ok {
			appendLog(j, line)
			if spec.Progress != nil {
				if p, ok := spec.Progress(line); ok {
					j.Progress = p
				}
			}
		}
		m.mu.Unlock()
	}, program, args...)

	switch {
	case ctx.Err() != nil:
		m.finish(def.ID, StateCancelled, "cancelled", 0)
	case res.Success:
		m.finishOK(def.ID)
	default:
		m.finish(def.ID, StateFailed, failureMessage(res), exitCode(res.Err))
	}
}

// finish records a terminal non-success outcome.
func (m *Manager) finish(id string, state RunState, errMsg string, code int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return
	}
	j.State = state
	j.Error = errMsg
	j.ExitCode = code
	j.EndedAt = time.Now()
}

// finishOK records a successful outcome and pins progress to 100%.
func (m *Manager) finishOK(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return
	}
	j.State = StateSucceeded
	j.Progress.Percent = 100
	j.EndedAt = time.Now()
}

// command wraps a spec's program/args with the low-priority prefix (nice/ionice)
// so a running job yields CPU and disk to the webserver. With no prefix
// available it returns the command unchanged. The prefix tools exec-chain into
// the target, so its stdout and exit code pass straight through.
func (m *Manager) command(spec Spec) (string, []string) {
	if len(m.nicePrefix) == 0 {
		return spec.Program, spec.Args
	}
	args := append(append([]string(nil), m.nicePrefix[1:]...), spec.Program)
	args = append(args, spec.Args...)
	return m.nicePrefix[0], args
}

// detectNicePrefix builds the "run at low priority" command prefix from the
// tools present on the host: ionice (idle I/O class) then nice (lowest CPU
// priority). Anything missing is skipped, so it degrades cleanly on a dev box
// that lacks them.
func detectNicePrefix() []string {
	var prefix []string
	if _, err := exec.LookPath("ionice"); err == nil {
		prefix = append(prefix, "ionice", "-c", "3")
	}
	if _, err := exec.LookPath("nice"); err == nil {
		prefix = append(prefix, "nice", "-n", "19")
	}
	return prefix
}

// appendLog adds a non-blank output line to the job's capped log ring. Caller
// holds m.mu.
func appendLog(j *Job, line string) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	j.Log = append(j.Log, line)
	if len(j.Log) > maxLogLines {
		j.Log = j.Log[len(j.Log)-maxLogLines:]
	}
}

// validatePath rejects empty or non-absolute paths with a caller-friendly error.
func validatePath(label, p string) error {
	if p == "" {
		return fmt.Errorf("%s is required", label)
	}
	if !strings.HasPrefix(p, "/") {
		return fmt.Errorf("%s must be an absolute path", label)
	}
	return nil
}

// exitCode extracts a process exit code from a command error, or 0 if the error
// isn't an exit (e.g. the binary was missing).
func exitCode(err error) int {
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		return ee.ExitCode()
	}
	return 0
}

// failureMessage renders a short reason from a failed command result.
func failureMessage(res sysops.Result) string {
	if s := firstLine(res.Stderr); s != "" {
		return s
	}
	if res.Err != nil {
		return res.Err.Error()
	}
	return "command failed"
}

// firstLine returns the first non-blank line of s, or "".
func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}

// newID returns a short random hex id for a job.
func newID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
