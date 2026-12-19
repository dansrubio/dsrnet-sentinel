// modules/cmd/sentinel/ping_test.go
// Tests for "sentinel ping": argument validation and a real loopback probe that skips without ICMP permission.
// Used by go test only; depends on the fixtures of common_test.go.

package main

import (
	"strings"
	"testing"
)

func TestPingArgumentValidation(t *testing.T) {
	env := newTestEnv(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no host", []string{"ping"}, "accepts 1 arg"},
		{"two hosts", []string{"ping", "a", "b"}, "accepts 1 arg"},
		{"blank host", []string{"ping", "  "}, "host must not be empty"},
		{"zero count", []string{"ping", "--count", "0", "127.0.0.1"}, "--count must be >= 1"},
		{"negative count", []string{"ping", "--count", "-2", "127.0.0.1"}, "--count must be >= 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errText := execCLI(t, env, tt.args...)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if !strings.Contains(errText, tt.want) {
				t.Errorf("stderr = %q, want it to contain %q", errText, tt.want)
			}
			if out != "" {
				t.Errorf("stdout = %q, want it empty", out)
			}
		})
	}
}

// The ping command must not need, read or create the store.
func TestPingDoesNotTouchTheStore(t *testing.T) {
	env := newTestEnv(t)
	execCLI(t, env, "ping", "--count", "1", "127.0.0.1", "--format", "json")
	if _, err := openStoreReadOnly(mustConfig(t, env), fakePaths{dir: env.dir}); err == nil {
		t.Error("the ping command created the database")
	}
}

func TestPingLoopbackJSON(t *testing.T) {
	env := newTestEnv(t)
	code, out, errText := execCLI(t, env, "ping", "--count", "2", "127.0.0.1", "--format", "json")
	if code != 0 {
		lower := strings.ToLower(errText)
		if code == 4 && (strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted")) {
			t.Skipf("ICMP is not permitted for this user: %s", strings.TrimSpace(errText))
		}
		t.Fatalf("exit code = %d, want 0 or a skippable permission error (stderr: %s)", code, errText)
	}

	got := decodeJSON[pingPayload](t, out)
	if got.Target != "127.0.0.1" || got.Sent != 2 || got.Method == "" {
		t.Errorf("payload = %+v, want target 127.0.0.1, 2 sent and a method", got)
	}
	if got.Received < 0 || got.Received > got.Sent || got.LossPercent < 0 || got.LossPercent > 100 {
		t.Errorf("payload = %+v has impossible counters", got)
	}
}

func TestPingLoopbackTable(t *testing.T) {
	env := newTestEnv(t)
	code, out, errText := execCLI(t, env, "ping", "--count", "1", "127.0.0.1", "--format", "table")
	if code != 0 {
		lower := strings.ToLower(errText)
		if code == 4 && (strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted")) {
			t.Skipf("ICMP is not permitted for this user: %s", strings.TrimSpace(errText))
		}
		t.Fatalf("exit code = %d (stderr: %s)", code, errText)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("table has %d lines, want a header and one row:\n%s", len(lines), out)
	}
	for _, col := range []string{"TARGET", "SENT", "RECV", "LOSS%", "MIN(ms)", "MEAN(ms)", "MAX(ms)", "JITTER(ms)", "METHOD"} {
		if !strings.Contains(lines[0], col) {
			t.Errorf("header %q lacks %q", lines[0], col)
		}
	}
}

func TestMillis(t *testing.T) {
	if got := millis(1500 * 1000); got != 1.5 { // 1.5 ms in nanoseconds
		t.Errorf("millis(1.5ms) = %v, want 1.5", got)
	}
}
