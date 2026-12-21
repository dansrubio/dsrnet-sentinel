// modules/cmd/sentinel/daemon_test.go
// Tests for "sentinel daemon": --print-unit, --dry-run, status and the failure without systemd; systemctl never runs.
// Used by go test only; depends on the fixtures of common_test.go and on modules/platform.

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// fakeSentineld creates a file that stands for the sentineld binary.
func fakeSentineld(t *testing.T, env testEnv) string {
	t.Helper()
	path := filepath.Join(env.dir, "bin", "sentineld")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDaemonInstallPrintUnit(t *testing.T) {
	env := newTestEnv(t)
	code, stdout, stderr := execCLI(t, env, "daemon", "install", "--print-unit")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	for _, want := range []string{"[Unit]", "ExecStart=", "[Install]", "Restart=on-failure", "--foreground"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("unit does not contain %q:\n%s", want, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(env.dir, ".config")); !os.IsNotExist(err) {
		t.Errorf("--print-unit wrote under the home directory (stat error: %v)", err)
	}
}

func TestDaemonInstallPrintUnitWithBinary(t *testing.T) {
	env := newTestEnv(t)
	bin := fakeSentineld(t, env)
	code, stdout, stderr := execCLI(t, env, "daemon", "install", "--print-unit", "--binary", bin)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout, "ExecStart="+bin+" --foreground") {
		t.Errorf("unit does not run %s:\n%s", bin, stdout)
	}
}

func TestDaemonInstallDryRunWritesNothing(t *testing.T) {
	env := newTestEnv(t)
	bin := fakeSentineld(t, env)
	code, stdout, stderr := execCLI(t, env, "daemon", "install", "--dry-run", "--binary", bin)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	for _, want := range []string{
		"would write unit to:", "sentineld.service",
		"systemctl --user daemon-reload", "systemctl --user enable --now sentineld.service",
		"--- unit content ---", "ExecStart=" + bin,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("dry-run output does not contain %q:\n%s", want, stdout)
		}
	}
	for _, dir := range []string{".config", "xdg-config"} {
		if _, err := os.Stat(filepath.Join(env.dir, dir)); !os.IsNotExist(err) {
			t.Errorf("--dry-run created %s (stat error: %v)", dir, err)
		}
	}
}

func TestDaemonInstallMissingBinaryIsExit1(t *testing.T) {
	env := newTestEnv(t)
	code, _, stderr := execCLI(t, env, "daemon", "install", "--dry-run", "--binary", filepath.Join(env.dir, "nope"))
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr, "nope") {
		t.Errorf("stderr = %q, want it to name the binary", stderr)
	}
}

func TestDaemonStatusJSON(t *testing.T) {
	env := newTestEnv(t)
	if _, err := os.Stat(platform.SystemUnitPath(platform.DefaultServiceName)); err == nil {
		t.Skip("a packaged unit is installed on this machine")
	}
	code, stdout, stderr := execCLI(t, env, "daemon", "status", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	got := decodeJSON[daemonStatusPayload](t, stdout)
	if got.Installed || got.Running || got.Enabled {
		t.Errorf("status = %+v, want not installed, not enabled, not running", got)
	}
	if got.ConfigExists || got.DBExists {
		t.Errorf("status = %+v, want no config and no database in a fresh home", got)
	}
	if got.Detail == "" || got.ConfigPath == "" || got.DBPath == "" {
		t.Errorf("status = %+v, want a detail and both paths", got)
	}
}

func TestDaemonStatusTable(t *testing.T) {
	env := newTestEnv(t)
	code, stdout, stderr := execCLI(t, env, "daemon", "status", "--format", "table")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	for _, want := range []string{"installed", "running", "linger_enabled", "db_path"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("table does not contain %q:\n%s", want, stdout)
		}
	}
}

// Without systemd, install fails with exit 1. The real install is never run here:
// it needs a live systemd user session and would modify the developer's home.
func TestDaemonInstallWithoutSystemd(t *testing.T) {
	if _, err := platform.LookPath("systemctl"); err == nil {
		t.Skip("systemctl is available; the real install is integration-only")
	}
	env := newTestEnv(t)
	bin := fakeSentineld(t, env)
	code, _, stderr := execCLI(t, env, "daemon", "install", "--binary", bin)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := "systemd"
	if runtime.GOOS != "linux" {
		want = "not supported"
	}
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
}

func TestDaemonHelpListsSubcommands(t *testing.T) {
	env := newTestEnv(t)
	code, stdout, stderr := execCLI(t, env, "daemon", "--help")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	for _, want := range []string{"install", "uninstall", "status"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help does not list %q:\n%s", want, stdout)
		}
	}
}

func TestPurgeData(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	cache := filepath.Join(dir, "cache", appDirName)
	for _, d := range []string{data, cache} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{
		filepath.Join(data, "telemetry.db"), filepath.Join(data, "telemetry.db-wal"),
		filepath.Join(data, "keep.txt"), filepath.Join(cache, "geo"),
	} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var out uninstallPayload
	if err := purgeData(data, cache, &out); err != nil {
		t.Fatal(err)
	}
	if !out.DBRemoved || !out.CacheRemoved || len(out.RemovedPaths) != 3 {
		t.Errorf("payload = %+v, want the db and cache removed (3 paths)", out)
	}
	if _, err := os.Stat(filepath.Join(data, "keep.txt")); err != nil {
		t.Errorf("purge removed an unrelated file: %v", err)
	}

	// A cache directory that is not the application's own is left alone.
	other := filepath.Join(dir, "other")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	var skipped uninstallPayload
	if err := purgeData(data, other, &skipped); err != nil {
		t.Fatal(err)
	}
	if skipped.CacheRemoved {
		t.Error("purge removed a directory that is not dsrnet-sentinel's own")
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("foreign cache directory is gone: %v", err)
	}
}
