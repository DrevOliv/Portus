// Package sysops is the single layer that runs external system commands
// (nmcli, systemctl, mount, rsync, ...). Everything that mutates the Pi goes
// through here, so command execution is consistent, testable, and safe.
package sysops

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
)

// Result is the outcome of running a single command.
//
// Success is true only when the process exited 0. Stderr is captured for
// diagnostics but is NOT itself a failure signal — many tools write
// informational text to stderr while still succeeding.
type Result struct {
	Success bool   // process exited 0
	Stdout  string // captured standard output
	Stderr  string // captured standard error (informational, not failure)
	Command string // the full command line, for logging/debugging
	Err     error  // non-nil if the command failed to start or exited non-zero
}

// Runner runs a command and returns its Result. It is an interface so a fake
// implementation can stand in during tests and local dev on macOS, where the
// real system tools (nmcli, systemctl, ...) don't exist.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) Result
	// RunInput is like Run but feeds stdin to the command — needed for tools
	// like chpasswd that read from standard input.
	RunInput(ctx context.Context, stdin, name string, args ...string) Result
}

// Exec is the real Runner, backed by os/exec. It is the implementation used on
// the Raspberry Pi.
//
// It is an empty struct: it holds no state, so a zero value (sysops.Exec{}) is
// ready to use.
type Exec struct{}

// compile-time check that Exec satisfies the Runner interface.
var _ Runner = Exec{}

// Run executes name with args and returns the captured Result.
//
// Arguments are passed individually (never through a shell), so values like an
// SSID or password are treated as literal data — there is no shell-injection
// surface. The ctx bounds the command: if it is cancelled or times out, the
// process is killed.
func (Exec) Run(ctx context.Context, name string, args ...string) Result {
	return Exec{}.RunInput(ctx, "", name, args...)
}

// RunInput executes name with args, feeding stdin to the command's standard
// input, and returns the captured Result.
func (Exec) RunInput(ctx context.Context, stdin, name string, args ...string) Result {
	cmd := exec.CommandContext(ctx, name, args...)

	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	return Result{
		Success: err == nil,
		Stdout:  stdout.String(),
		Stderr:  stderr.String(),
		Command: commandLine(name, args),
		Err:     err,
	}
}

// commandLine renders a command and its args as a single string for logging.
// This is display-only; it is never re-parsed or handed to a shell.
func commandLine(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}
