package jobs

import (
	"slices"
	"strings"
	"testing"
)

func TestParseProgress(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		want   Progress
		wantOK bool
	}{
		{"midway", "  1,234,567  45%  110.20MB/s    0:00:12", Progress{Percent: 45, Bytes: 1234567, Speed: "110.20MB/s"}, true},
		{"complete", " 22,020,096 100%   39.00MB/s    0:00:00 (xfr#3, to-chk=0/3)", Progress{Percent: 100, Bytes: 22020096, Speed: "39.00MB/s"}, true},
		{"file name line", "photos/img_0001.jpg", Progress{}, false},
		{"status line", "sending incremental file list", Progress{}, false},
		{"blank", "", Progress{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseProgress(tt.line)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestValidateFlags(t *testing.T) {
	ok := [][]string{
		{"-a", "--info=progress2,name0,stats2", "--partial-dir=.rsync-partial", "--timeout=30"},
		nil,
	}
	for _, flags := range ok {
		if err := ValidateFlags(flags); err != nil {
			t.Errorf("ValidateFlags(%v) = %v, want nil", flags, err)
		}
	}

	bad := map[string][]string{
		"reserved -e":        {"-e"},
		"reserved --rsh=val": {"--rsh=ssh"},
		"space in flag":      {"-a -v"},
		"missing dash":       {"archive"},
		"empty flag":         {""},
	}
	for name, flags := range bad {
		if err := ValidateFlags(flags); err == nil {
			t.Errorf("%s: ValidateFlags(%v) = nil, want error", name, flags)
		}
	}
}

func TestRsyncArgs(t *testing.T) {
	job := Job{Source: "/mnt/data", DestPath: "/backups/data"}
	set := Settings{
		Flags:   []string{"-a", "--info=progress2"},
		BwLimit: "5m",
		Server:  Server{Host: "nas", User: "bob", Port: 2222},
	}
	args := rsyncArgs(job, set, set.Flags)

	// source is given a trailing slash (copy contents), dest is user@host:path.
	if got := args[len(args)-2]; got != "/mnt/data/" {
		t.Errorf("source = %q, want /mnt/data/", got)
	}
	if got := args[len(args)-1]; got != "bob@nas:/backups/data" {
		t.Errorf("dest = %q, want bob@nas:/backups/data", got)
	}
	if !slices.Contains(args, "--bwlimit=5m") {
		t.Errorf("args %v missing --bwlimit=5m", args)
	}
	// -e carries the ssh transport with the configured port and tuned options.
	i := slices.Index(args, "-e")
	if i < 0 || i+1 >= len(args) {
		t.Fatalf("args %v missing -e transport", args)
	}
	rsh := args[i+1]
	if !strings.HasPrefix(rsh, "ssh -p 2222 ") {
		t.Errorf("transport = %q, want prefix 'ssh -p 2222 '", rsh)
	}
	if !strings.Contains(rsh, "ServerAliveInterval=5") {
		t.Errorf("transport %q missing tuned ssh options", rsh)
	}
}

func TestRsyncSpecFallsBackToDefaultFlags(t *testing.T) {
	spec, err := rsyncSpec(Job{Source: "/a", DestPath: "/b"}, Settings{Server: Server{Host: "h", User: "u"}})
	if err != nil {
		t.Fatalf("rsyncSpec: %v", err)
	}
	if spec.Program != "rsync" {
		t.Errorf("program = %q, want rsync", spec.Program)
	}
	// With no configured flags, DefaultFlags lead the argument list.
	if !slices.Equal(spec.Args[:len(DefaultFlags)], DefaultFlags) {
		t.Errorf("args %v don't start with DefaultFlags %v", spec.Args, DefaultFlags)
	}
}

func TestRsyncSpecRequiresServer(t *testing.T) {
	_, err := rsyncSpec(Job{Source: "/a", DestPath: "/b"}, Settings{})
	if err == nil {
		t.Fatal("rsyncSpec with no server = nil error, want error")
	}
}
