// Package sysops is the single layer that runs external system commands
// (nmcli, systemctl, mount, rsync, ...). Everything that mutates the Pi goes
// through here, so command execution is consistent, testable, and safe.
package sysops

import (
	"bufio"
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
	// RunStream is like Run but calls onLine for each line the command writes to
	// stdout, as it is produced — so long-running tools (rsync) can report live
	// progress instead of only a final blob. Lines are delimited by either "\n"
	// or "\r" (rsync redraws its progress line with a carriage return). stdout is
	// consumed by the callback and is not also collected into Result.Stdout;
	// stderr is still captured for diagnostics.
	RunStream(ctx context.Context, onLine func(line string), name string, args ...string) Result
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

// RunStream executes name with args and delivers stdout to onLine line by line
// (splitting on "\n" or "\r"), returning the captured Result once the process
// exits. Like Run, arguments are passed literally with no shell.
func (Exec) RunStream(ctx context.Context, onLine func(line string), name string, args ...string) Result {
	cmd := exec.CommandContext(ctx, name, args...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{Command: commandLine(name, args), Err: err}
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return Result{Command: commandLine(name, args), Stderr: stderr.String(), Err: err}
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024) // rsync file lists can be long
	scanner.Split(scanLinesCR)
	for scanner.Scan() {
		if onLine != nil {
			onLine(scanner.Text())
		}
	}

	// Wait after draining stdout so the pipe is fully read before reaping.
	err = cmd.Wait()
	return Result{
		Success: err == nil,
		Stderr:  stderr.String(),
		Command: commandLine(name, args),
		Err:     err,
	}
}

// scanLinesCR is a bufio.SplitFunc that breaks input on either "\n" or "\r".
// rsync's progress meter rewrites its line with a carriage return, so splitting
// on "\n" alone would buffer the whole run into a single token.
func scanLinesCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil // request more data
}

// commandLine renders a command and its args as a single string for logging.
// This is display-only; it is never re-parsed or handed to a shell.
func commandLine(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}
