// modules/platform/processes_linux_test.go
// Tests for the process reader against a fixture and a temporary /proc tree.
// Run by make test on Linux; depends on modules/domain, modules/platform and the standard library.

//go:build linux

package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestParseProcStatFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "proc_pid_stat"))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := parseProcStat(string(data))
	if !ok {
		t.Fatal("parseProcStat rejected the fixture")
	}
	want := domain.Process{
		Name: "my (proc) name", State: "S", Threads: 7, RSSBytes: 256,
		CPUTime: 1500 * time.Millisecond,
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseProcStatRejectsMalformed(t *testing.T) {
	for _, line := range []string{
		"",
		"no parentheses here",
		"123 (only) S 1 2",
		"123 (bad) S 1 1 0 -1 0 0 0 0 0 0 x 0 0 0 20 0 1 0 1 100 5 0 0",
	} {
		if _, ok := parseProcStat(line); ok {
			t.Errorf("parseProcStat(%q) should fail", line)
		}
	}
}

func TestListProcessesFakeProc(t *testing.T) {
	root := t.TempDir()
	writeProc := func(name, content string) {
		t.Helper()
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeProc("100", "100 (alpha) S 1 1 1 0 -1 0 0 0 0 0 10 0 0 0 20 0 1 0 1 100 10 0 0")
	writeProc("200", "200 (beta) R 1 1 1 0 -1 0 0 0 0 0 5 5 0 0 20 0 2 0 1 100 50 0 0")
	writeProc("300", "300 (gamma) D 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 1 100 5 0 0")
	writeProc("400", "not a stat line")
	if err := os.WriteFile(filepath.Join(root, "notes"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Process 200 has io counters; others have no readable io file.
	ioData := "rchar: 999\nread_bytes: 4096\nwrite_bytes: 1024\ncancelled_write_bytes: 7\n"
	if err := os.WriteFile(filepath.Join(root, "200", "io"), []byte(ioData), 0o600); err != nil {
		t.Fatal(err)
	}
	// Process 200 holds two sockets and one regular file; 300 has no fd dir.
	fdDir := filepath.Join(root, "200", "fd")
	if err := os.MkdirAll(fdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"3": "socket:[11]", "4": "socket:[12]", "5": "/dev/null",
	} {
		if err := os.Symlink(target, filepath.Join(fdDir, name)); err != nil {
			t.Fatal(err)
		}
	}

	got, err := listProcesses(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d processes, want 3: %+v", len(got), got)
	}
	// Ordered by resident memory: 200 (50 pages), 100 (10), 300 (5).
	if got[0].PID != 200 || got[0].Name != "beta" || got[0].State != "R" || got[0].Threads != 2 {
		t.Errorf("first = %+v, want PID 200 beta", got[0])
	}
	if got[0].RSSBytes != 50*uint64(os.Getpagesize()) {
		t.Errorf("rss = %d, want 50 pages", got[0].RSSBytes)
	}
	if got[0].CPUTime != 100*time.Millisecond {
		t.Errorf("cpu = %v, want 100ms", got[0].CPUTime)
	}
	if got[0].Connections != 2 {
		t.Errorf("connections = %d, want 2", got[0].Connections)
	}
	if got[0].DiskBytes != 5120 {
		t.Errorf("disk = %d, want 5120", got[0].DiskBytes)
	}
	if got[1].PID != 100 || got[1].Connections != -1 || got[1].DiskBytes != 0 {
		t.Errorf("second = %+v, want PID 100 with unknown connections and zero disk", got[1])
	}
	if got[2].PID != 300 || got[2].Connections != -1 {
		t.Errorf("third = %+v, want PID 300 with unknown connections", got[2])
	}
}

func TestParseProcIO(t *testing.T) {
	io := "rchar: 500\nwchar: 600\nsyscr: 9\nsyscw: 8\nread_bytes: 100\nwrite_bytes: 250\ncancelled_write_bytes: 99\n"
	if got := parseProcIO(io); got != 350 {
		t.Errorf("parseProcIO = %d, want 350", got)
	}
	for _, bad := range []string{"", "garbage", "read_bytes: nope\nwrite_bytes: -1\n"} {
		if got := parseProcIO(bad); got != 0 {
			t.Errorf("parseProcIO(%q) = %d, want 0", bad, got)
		}
	}
}

func TestListProcessesMissingRoot(t *testing.T) {
	if _, err := listProcesses(context.Background(), filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected an error for a missing proc root")
	}
}

func TestListProcessesCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ListProcesses(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
