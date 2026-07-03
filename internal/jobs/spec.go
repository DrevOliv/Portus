package jobs

import "fmt"

// Spec is what the manager actually executes: a program, its arguments, and an
// optional parser that turns a single output line into progress. It is the seam
// that keeps the queue/streaming core tool-agnostic — the core runs a Spec and
// never mentions rsync or ssh. Each job Type has a builder that produces a Spec
// from the job's config.
type Spec struct {
	Program  string
	Args     []string
	Progress func(line string) (Progress, bool) // nil => this tool has no progress to parse
}

// buildSpec turns a job into the concrete command to run. Adding a new backend
// (rclone for Google Drive/Nextcloud, restic, a raw command, …) means adding a
// case here plus that backend's own builder and progress parser — the manager
// core stays unchanged.
func buildSpec(j Job, set Settings) (Spec, error) {
	switch j.Type {
	case "", TypeRsync: // "" == rsync for jobs saved before Type existed
		return rsyncSpec(j, set)
	default:
		return Spec{}, fmt.Errorf("unknown job type %q", j.Type)
	}
}
