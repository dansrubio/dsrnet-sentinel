// modules/cmd/sentineld/main_test.go
// Tests for the sentineld entry point: flags, exit codes and wiring.
// Used by go test; depends on modules/config through the files it writes. Never touches the network.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

// writeConfig writes a configuration that stores its database in dir, with
// probes off so that nothing leaves the machine, followed by extra.
func writeConfig(t *testing.T, dir, extra string) (cfgPath, dbPath string) {
	t.Helper()
	dbPath = filepath.Join(dir, "t.db")
	content := "[storage]\npath = '" + dbPath + "'\n\n[probe]\nenabled = false\n\n" + extra
	cfgPath = filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfgPath, dbPath
}

func execute(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func skipUnlessLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("--once reads the traffic counters of the host, which this test supports on Linux only")
	}
}

func TestVersion(t *testing.T) {
	setup(t)
	code, stdout, _ := execute("--version")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if want := "dsrnet-sentinel sentineld " + version + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestBadFlagsExitWithTwo(t *testing.T) {
	setup(t)
	if code, _, stderr := execute("--nope"); code != 2 || !strings.Contains(stderr, "nope") {
		t.Errorf("unknown flag: code=%d stderr=%q, want 2 and a message", code, stderr)
	}
	if code, _, stderr := execute("extra"); code != 2 || !strings.Contains(stderr, "unexpected argument") {
		t.Errorf("positional argument: code=%d stderr=%q, want 2", code, stderr)
	}
}

func TestOnceCreatesTheDatabase(t *testing.T) {
	skipUnlessLinux(t)
	setup(t)
	cfgPath, dbPath := writeConfig(t, t.TempDir(), "[alerts]\nenabled = false\n")

	code, _, stderr := execute("--once", "--foreground", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, stderr)
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Errorf("database not created: %v", err)
	}
}

func TestOnceWithAlertsEnabled(t *testing.T) {
	skipUnlessLinux(t)
	setup(t)
	cfgPath, dbPath := writeConfig(t, t.TempDir(), `
[alerts]
enabled = true

[[alerts.rules]]
name = "never"
type = "internet_down"
target = "192.0.2.1"
failure_threshold = 3
severity = "critical"
notifiers = ["stdout"]
`)
	code, stdout, stderr := execute("--once", "--foreground", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want no notification", stdout)
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Errorf("database not created: %v", err)
	}
}

const bogusRule = "[[alerts.rules]]\nname = \"x\"\ntype = \"bogus\"\nseverity = \"info\"\n"

const deviceNewRule = "[[alerts.rules]]\nname = \"x\"\ntype = \"device_new\"\nseverity = \"info\"\n"

func TestInvalidConfigExitsWithTwo(t *testing.T) {
	setup(t)
	tests := map[string]struct{ extra, want string }{
		"bad log level":                     {"[daemon]\nlog_level = \"loud\"\n", "daemon.log_level"},
		"unsupported rule":                  {bogusRule, "unsupported rule type"},
		"device_new rule without notifiers": {deviceNewRule, "device_new rules require at least one notifier"},
		"syntax error":                      {"[daemon\n", "config:"},
		"unknown config key":                {"[daemon]\nsample_intervall = \"1s\"\n", "unknown key"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			cfgPath, dbPath := writeConfig(t, t.TempDir(), tc.extra)
			code, _, stderr := execute("--once", "--foreground", "--config", cfgPath)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if !strings.Contains(stderr, "config:") || !strings.Contains(stderr, tc.want) {
				t.Errorf("stderr = %q, want it to contain %q and %q", stderr, "config:", tc.want)
			}
			if _, err := os.Stat(dbPath); err == nil {
				t.Error("the database was created although the configuration is invalid")
			}
		})
	}
}

func TestLevelFrom(t *testing.T) {
	levels := map[string]string{"debug": "DEBUG", "info": "INFO", "warn": "WARN", "error": "ERROR", "x": "INFO"}
	for in, want := range levels {
		if got := levelFrom(in).String(); got != want {
			t.Errorf("levelFrom(%q) = %s, want %s", in, got, want)
		}
	}
}
