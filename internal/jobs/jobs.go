// Package jobs runs backup jobs one at a time and reports their live progress.
//
// A job is a one-shot, in-memory run: you give it a source folder and a
// destination folder, it queues behind any running job, executes once, and ends
// up done or failed. Finished jobs stay in the list only until removed; failed
// ones can be retried. Nothing about jobs is persisted — restarting the daemon
// clears them. What *is* persistent (the rsync flags, bandwidth cap, and
// destination server) lives in the daemon config and reaches the manager as
// Settings.
//
// The command a job runs is produced by a per-type builder (see spec.go), so
// the queue/streaming core is tool-agnostic: rsync-over-SSH is the only type
// today, but rclone/restic/a raw command can be added without touching it.
package jobs

import "time"

// RunState is where a job is in its lifecycle.
type RunState string

const (
	StateQueued    RunState = "queued"    // waiting for the worker (another job is running)
	StateRunning   RunState = "running"   // the command is executing now
	StateSucceeded RunState = "succeeded" // finished cleanly
	StateFailed    RunState = "failed"    // exited non-zero, failed to start, or misconfigured
	StateCancelled RunState = "cancelled" // stopped by the user (or daemon shutdown)
)

// active reports whether the job is queued or in progress — i.e. it occupies
// the worker, so it can't be removed or retried until it settles.
func (s RunState) active() bool { return s == StateQueued || s == StateRunning }

// Server is the destination SSH server rsync backups copy to. It lives in the
// global rsync Settings (configured once), not on each job — every rsync job
// targets this server and just picks a folder under it.
type Server struct {
	Host string `json:"host"`
	User string `json:"user"`
	Port int    `json:"port"` // 0 => ssh default (22)
}

// configured reports whether a server has enough to attempt a connection.
func (s Server) configured() bool { return s.Host != "" && s.User != "" }

// Settings are the global "rsync settings": the flags, bandwidth cap, and
// destination server that apply to every rsync job. They come from the daemon
// config, and the manager reads them afresh when a job starts (via a provider),
// so a settings change takes effect on the next run without restarting.
type Settings struct {
	// Flags is the rsync flag set every job uses; empty falls back to
	// DefaultFlags. This is the single place flags are configured.
	Flags []string

	// BwLimit caps rsync's transfer rate (rsync --bwlimit value, e.g. "5m",
	// "500k"); empty means unlimited. It's global because the cap protects the
	// WAN uplink shared with connected clients — a property of the box, not of
	// any one job.
	BwLimit string

	// Server is the destination SSH server all rsync jobs copy to.
	Server Server

	// SSHOptions are the ssh -i/-o identity flags (the daemon's key + known_hosts)
	// injected into the rsync transport so it authenticates as Portus. Supplied by
	// the daemon, not user config; empty means "use ssh's defaults".
	SSHOptions []string
}

// Job types. Only rsync exists today; the manager runs whatever command a
// type's builder produces, so adding rclone/restic/etc. later is a new type +
// builder, not a change to the queue/streaming core.
const (
	TypeRsync = "rsync"
)

// Progress is the live transfer position, parsed from rsync --info=progress2.
type Progress struct {
	Percent int    `json:"percent"` // 0–100, overall
	Bytes   int64  `json:"bytes"`   // bytes transferred so far
	Speed   string `json:"speed"`   // rsync's rate string, e.g. "1.20MB/s"
}

// Job is a single run: its definition (what to copy) and its live state, in one
// struct because a job runs exactly once. It is never persisted — a snapshot is
// returned to API callers who poll for progress. For the rsync type, Source is
// an absolute path on the Pi and DestPath is the folder on the configured
// Server to copy it into; the flags/bwlimit/server all come from Settings.
type Job struct {
	ID       string `json:"id"`
	Name     string `json:"name"`      // optional label for the list
	Type     string `json:"type"`      // "rsync"
	Source   string `json:"source"`    // absolute path on the Pi to back up
	DestPath string `json:"dest_path"` // folder on the configured Server

	State     RunState  `json:"state"`
	Progress  Progress  `json:"progress"`
	Log       []string  `json:"log"` // recent output lines (capped ring)
	Error     string    `json:"error,omitempty"`
	ExitCode  int       `json:"exit_code"`
	CreatedAt time.Time `json:"created_at"`
	StartedAt time.Time `json:"started_at,omitzero"` // set when the worker picks it up
	EndedAt   time.Time `json:"ended_at,omitzero"`
}

// clone returns a deep copy so callers can read a job without racing the worker
// that mutates the live one.
func (j *Job) clone() *Job {
	if j == nil {
		return nil
	}
	c := *j
	c.Log = append([]string(nil), j.Log...)
	return &c
}
