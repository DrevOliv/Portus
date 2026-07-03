package sysops

import (
	"context"
	"time"
)

// Call records a single invocation the FakeRunner received, so tests can assert
// exactly which command (and arguments, and stdin) the code under test ran.
type Call struct {
	Name  string
	Args  []string
	Stdin string
}

// FakeRunner is a test/dev stand-in for Exec. It never touches the system: it
// records the calls it receives and returns canned Results.
//
// Zero value is usable and returns a successful empty Result for every call.
// Set Result to control what Run returns, or set ResultFor to vary the response
// by command name.
type FakeRunner struct {
	// Calls is the ordered history of every Run invocation.
	Calls []Call

	// Result is returned for any command with no specific override. Its Command
	// field is filled in automatically from the actual call.
	Result Result

	// ResultFor maps a command name (e.g. "nmcli") to the Result to return for
	// it, overriding Result. Optional.
	ResultFor map[string]Result

	// StreamLines are the lines RunStream feeds to its callback, in order, to
	// simulate a tool's live output (e.g. rsync progress). Empty means RunStream
	// emits nothing and returns immediately.
	StreamLines []string

	// StreamDelay pauses between emitted StreamLines, so dev/tests can observe a
	// run in flight (and exercise cancellation). Zero emits with no delay.
	StreamDelay time.Duration
}

// compile-time check that *FakeRunner satisfies the Runner interface.
var _ Runner = (*FakeRunner)(nil)

// Run records the call and returns the configured Result. A pointer receiver is
// used so appends to Calls are visible to the test that holds the FakeRunner.
func (f *FakeRunner) Run(ctx context.Context, name string, args ...string) Result {
	return f.RunInput(ctx, "", name, args...)
}

// RunInput records the call (including stdin) and returns the configured Result.
func (f *FakeRunner) RunInput(_ context.Context, stdin, name string, args ...string) Result {
	f.Calls = append(f.Calls, Call{Name: name, Args: args, Stdin: stdin})

	res := f.Result
	if specific, ok := f.ResultFor[name]; ok {
		res = specific
	}
	res.Command = commandLine(name, args)
	return res
}

// RunStream records the call, feeds StreamLines to onLine (pausing StreamDelay
// between them, and stopping early if ctx is cancelled), then returns the
// configured Result — so the job manager can be exercised without real rsync.
func (f *FakeRunner) RunStream(ctx context.Context, onLine func(line string), name string, args ...string) Result {
	f.Calls = append(f.Calls, Call{Name: name, Args: args})

	for _, line := range f.StreamLines {
		if f.StreamDelay > 0 {
			select {
			case <-ctx.Done():
				return f.streamResult(name, args, ctx.Err())
			case <-time.After(f.StreamDelay):
			}
		} else if ctx.Err() != nil {
			return f.streamResult(name, args, ctx.Err())
		}
		if onLine != nil {
			onLine(line)
		}
	}
	return f.streamResult(name, args, nil)
}

// streamResult picks the Result RunStream returns, honouring ResultFor/Result
// overrides but forcing a failure when the context was cancelled mid-stream.
func (f *FakeRunner) streamResult(name string, args []string, ctxErr error) Result {
	res := f.Result
	if specific, ok := f.ResultFor[name]; ok {
		res = specific
	}
	res.Command = commandLine(name, args)
	if ctxErr != nil {
		res.Success = false
		res.Err = ctxErr
	}
	return res
}

// LastCall returns the most recent recorded call and whether one exists.
// Convenience for the common "assert what was run" test.
func (f *FakeRunner) LastCall() (Call, bool) {
	if len(f.Calls) == 0 {
		return Call{}, false
	}
	return f.Calls[len(f.Calls)-1], true
}
