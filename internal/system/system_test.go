package system

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"portable-router/internal/sysops"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSetLoginPasswordRunsChpasswdWithStdin(t *testing.T) {
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	svc := New(fake, "admin", quietLog())

	if err := svc.SetLoginPassword(context.Background(), "s3cret"); err != nil {
		t.Fatal(err)
	}

	call, ok := fake.LastCall()
	if !ok || call.Name != "chpasswd" {
		t.Fatalf("expected chpasswd to run, got %+v", call)
	}
	if call.Stdin != "admin:s3cret" {
		t.Errorf("stdin = %q, want %q", call.Stdin, "admin:s3cret")
	}
}

func TestSetLoginPasswordUsesConfiguredUser(t *testing.T) {
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	svc := New(fake, "server", quietLog())

	if err := svc.SetLoginPassword(context.Background(), "pw"); err != nil {
		t.Fatal(err)
	}
	call, _ := fake.LastCall()
	if call.Stdin != "server:pw" {
		t.Errorf("stdin = %q, want %q", call.Stdin, "server:pw")
	}
}

func TestSetLoginPasswordReturnsErrorOnFailure(t *testing.T) {
	fake := &sysops.FakeRunner{Result: sysops.Result{Success: false, Stderr: "chpasswd: user 'admin' does not exist"}}
	svc := New(fake, "admin", quietLog())

	if err := svc.SetLoginPassword(context.Background(), "pw"); err == nil {
		t.Fatal("expected an error when chpasswd fails")
	}
}
