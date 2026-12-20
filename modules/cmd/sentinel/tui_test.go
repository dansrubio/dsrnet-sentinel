// modules/cmd/sentinel/tui_test.go
// Tests for "sentinel tui": flag validation and the missing-store exit code; the interactive program is never run.
// Used by go test only; depends on the fixtures of common_test.go.

package main

import (
	"strings"
	"testing"
)

func TestTuiInvalidFlagsAreExit1(t *testing.T) {
	env := newTestEnv(t)
	tests := map[string][]string{
		"interval zero":     {"tui", "--interval", "0s"},
		"interval negative": {"tui", "--interval", "-1s"},
		"interval too big":  {"tui", "--interval", "61s"},
		"window negative":   {"tui", "--window", "-1s"},
		"window zero":       {"tui", "--window", "0s"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			code, _, errText := execCLI(t, env, args...)
			if code != 1 {
				t.Fatalf("exit code = %d, want 1 (stderr: %s)", code, errText)
			}
			if !strings.Contains(errText, "--interval") && !strings.Contains(errText, "--window") {
				t.Errorf("stderr should name the flag, got %q", errText)
			}
		})
	}
}

func TestTuiMissingStoreIsExit2(t *testing.T) {
	env := newTestEnv(t) // the database file is not created
	code, _, errText := execCLI(t, env, "tui")
	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (stderr: %s)", code, errText)
	}
}
