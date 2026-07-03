package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"portus/internal/sysops"
)

func TestShellQuote(t *testing.T) {
	cases := map[string]string{
		"/backups/photos": `'/backups/photos'`,
		"/a b/c":          `'/a b/c'`,
		"/it's":           `'/it'\''s'`,
	}
	for in, want := range cases {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateDevice(t *testing.T) {
	ok := []string{"/dev/sda1", "/dev/mmcblk0p2"}
	for _, d := range ok {
		if err := validateDevice(d); err != nil {
			t.Errorf("validateDevice(%q) = %v, want nil", d, err)
		}
	}
	bad := []string{"", "sda1", "/etc/passwd", "/dev/../etc/passwd"}
	for _, d := range bad {
		if err := validateDevice(d); err == nil {
			t.Errorf("validateDevice(%q) = nil, want error", d)
		}
	}
}

func TestDrivesParsesLsblk(t *testing.T) {
	const out = `{
	  "blockdevices": [
	    {"name":"sda","path":"/dev/sda","size":"465.8G","fstype":null,"label":null,"mountpoint":null,
	      "children":[
	        {"name":"sda1","path":"/dev/sda1","size":"465.8G","fstype":"ext4","label":"Backup","mountpoint":"/mnt/sda1"}
	      ]},
	    {"name":"sdb","path":"/dev/sdb","size":"32G","fstype":"vfat","label":"USB","mountpoint":null}
	  ]
	}`
	run := &sysops.FakeRunner{ResultFor: map[string]sysops.Result{
		"lsblk": {Success: true, Stdout: out},
	}}
	s := New(run, t.TempDir(), nil)

	drives, err := s.Drives(context.Background())
	if err != nil {
		t.Fatalf("Drives: %v", err)
	}
	// The whole disk sda (no fstype) is skipped; its partition and the flat sdb remain.
	if len(drives) != 2 {
		t.Fatalf("got %d drives, want 2: %+v", len(drives), drives)
	}
	if drives[0].Path != "/dev/sda1" || drives[0].FSType != "ext4" || drives[0].Mountpoint != "/mnt/sda1" {
		t.Errorf("sda1 parsed wrong: %+v", drives[0])
	}
	if drives[1].Path != "/dev/sdb" || drives[1].Mountpoint != "" {
		t.Errorf("sdb parsed wrong: %+v", drives[1])
	}
}

func TestDrivesHidesSystemAndVirtual(t *testing.T) {
	// A realistic Pi: the boot SD (mmcblk0: bootfs + rootfs), a zram swap device,
	// and one external USB drive (sda1). Only the USB drive should be offered.
	const out = `{
	  "blockdevices": [
	    {"name":"mmcblk0","path":"/dev/mmcblk0","size":"29.7G","fstype":null,"label":null,"mountpoint":null,
	      "children":[
	        {"name":"mmcblk0p1","path":"/dev/mmcblk0p1","size":"512M","fstype":"vfat","label":"bootfs","mountpoint":"/boot/firmware"},
	        {"name":"mmcblk0p2","path":"/dev/mmcblk0p2","size":"29.2G","fstype":"ext4","label":"rootfs","mountpoint":"/"}
	      ]},
	    {"name":"zram0","path":"/dev/zram0","size":"1G","fstype":"swap","label":null,"mountpoint":"[SWAP]"},
	    {"name":"sda","path":"/dev/sda","size":"64G","fstype":null,"label":null,"mountpoint":null,
	      "children":[
	        {"name":"sda1","path":"/dev/sda1","size":"64G","fstype":"exfat","label":"PHOTOS","mountpoint":null}
	      ]}
	  ]
	}`
	run := &sysops.FakeRunner{ResultFor: map[string]sysops.Result{
		"lsblk": {Success: true, Stdout: out},
	}}
	s := New(run, t.TempDir(), nil)

	drives, err := s.Drives(context.Background())
	if err != nil {
		t.Fatalf("Drives: %v", err)
	}
	if len(drives) != 1 {
		t.Fatalf("got %d drives, want 1 (only the external USB): %+v", len(drives), drives)
	}
	if drives[0].Path != "/dev/sda1" || drives[0].Label != "PHOTOS" {
		t.Errorf("expected external sda1, got %+v", drives[0])
	}
}

func TestRemoteBrowseParses(t *testing.T) {
	run := &sysops.FakeRunner{ResultFor: map[string]sysops.Result{
		"ssh": {Success: true, Stdout: "photos/\ndocs/\nreadme.txt\n"},
	}}
	s := New(run, t.TempDir(), nil)

	got, err := s.RemoteBrowse(context.Background(), Server{Host: "nas", User: "bob"}, "/backups")
	if err != nil {
		t.Fatalf("RemoteBrowse: %v", err)
	}
	if got.Parent != "/" {
		t.Errorf("parent = %q, want /", got.Parent)
	}
	// Directories sort first, then the file; paths are joined onto the base.
	want := []Entry{
		{Name: "docs", Path: "/backups/docs", IsDir: true},
		{Name: "photos", Path: "/backups/photos", IsDir: true},
		{Name: "readme.txt", Path: "/backups/readme.txt", IsDir: false},
	}
	if len(got.Entries) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(got.Entries), len(want), got.Entries)
	}
	for i := range want {
		if got.Entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, got.Entries[i], want[i])
		}
	}
}

func TestRemoteBrowseRequiresServer(t *testing.T) {
	s := New(&sysops.FakeRunner{}, t.TempDir(), nil)
	if _, err := s.RemoteBrowse(context.Background(), Server{}, "/x"); err == nil {
		t.Error("RemoteBrowse with no server = nil, want error")
	}
}

func TestLocalBrowse(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "beta"))
	mustMkdir(t, filepath.Join(root, "alpha"))
	mustWrite(t, filepath.Join(root, "file.txt"))

	s := New(&sysops.FakeRunner{}, t.TempDir(), nil)
	got, err := s.Browse(root)
	if err != nil {
		t.Fatalf("Browse: %v", err)
	}
	// dirs first (alpha, beta), then the file.
	names := []string{got.Entries[0].Name, got.Entries[1].Name, got.Entries[2].Name}
	if names[0] != "alpha" || names[1] != "beta" || names[2] != "file.txt" {
		t.Errorf("order = %v, want [alpha beta file.txt]", names)
	}
	if !got.Entries[0].IsDir || got.Entries[2].IsDir {
		t.Errorf("IsDir flags wrong: %+v", got.Entries)
	}
}

func TestLocalBrowseRejectsRelative(t *testing.T) {
	s := New(&sysops.FakeRunner{}, t.TempDir(), nil)
	if _, err := s.Browse("relative/path"); err == nil {
		t.Error("Browse(relative) = nil, want error")
	}
}

func TestMountCreatesFolderAndMounts(t *testing.T) {
	base := t.TempDir()
	run := &sysops.FakeRunner{Result: sysops.Result{Success: true}}
	s := New(run, base, nil)

	mp, err := s.Mount(context.Background(), "/dev/sda1")
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	want := filepath.Join(base, "sda1")
	if mp != want {
		t.Errorf("mountpoint = %q, want %q", mp, want)
	}
	if fi, err := os.Stat(want); err != nil || !fi.IsDir() {
		t.Errorf("mountpoint folder not created: %v", err)
	}
	call, _ := run.LastCall()
	if call.Name != "mount" || len(call.Args) != 2 || call.Args[0] != "/dev/sda1" || call.Args[1] != want {
		t.Errorf("mount call = %+v, want mount /dev/sda1 %s", call, want)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}
