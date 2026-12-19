// modules/cmd/sentinel/root_test.go
// Tests for the root command: --version, --help, unknown commands, --format validation and error output.
// Used by go test only; depends on the fixtures of common_test.go.

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	newTestEnv(t)
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errOut.String())
	}
	if !strings.Contains(out.String(), version) || !strings.Contains(out.String(), "sentinel") {
		t.Errorf("stdout = %q, want a line with the version %q", out.String(), version)
	}
}

func TestRunHelp(t *testing.T) {
	newTestEnv(t)
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errOut.String())
	}
	help := out.String()
	for _, want := range []string{"Usage:", "status", "speed", "events", "ping", "--config", "--format", "--version"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not mention %q:\n%s", want, help)
		}
	}
	for _, absent := range []string{"usage ", "devices", "report", "wol", "geo", "daemon", "tui"} {
		for _, line := range strings.Split(help, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), absent) && strings.Contains(line, "  ") {
				t.Errorf("help lists a command of a later phase: %q", line)
			}
		}
	}
	if errOut.Len() != 0 {
		t.Errorf("stderr = %q, want it empty", errOut.String())
	}
}

func TestRunUnknownCommand(t *testing.T) {
	newTestEnv(t)
	var out, errOut bytes.Buffer
	if code := run([]string{"frobnicate"}, &out, &errOut); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "unknown command") {
		t.Errorf("stderr = %q, want it to contain \"unknown command\"", errOut.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want it empty", out.String())
	}
}

func TestRunInvalidFormatFailsBeforeAnySubcommandWork(t *testing.T) {
	env := newTestEnv(t) // no database exists: reaching the store would give exit 2
	for _, args := range [][]string{
		{"--format", "bogus", "status"},
		{"status", "--format", "bogus"},
		{"events", "--format=bogus"},
		{"ping", "--format", "bogus", "127.0.0.1"},
	} {
		var out, errOut bytes.Buffer
		code := run(append([]string{"--config", env.cfgPath}, args...), &out, &errOut)
		if code != 1 {
			t.Errorf("%v: exit code = %d, want 1", args, code)
		}
		if !strings.Contains(errOut.String(), `invalid --format "bogus"`) {
			t.Errorf("%v: stderr = %q, want an invalid --format message", args, errOut.String())
		}
		if out.Len() != 0 {
			t.Errorf("%v: stdout = %q, want it empty", args, out.String())
		}
	}
}

func TestRunWithoutArgumentsShowsHelp(t *testing.T) {
	newTestEnv(t)
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr: %s)", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Available Commands") {
		t.Errorf("stdout = %q, want the usage text", out.String())
	}
}

func TestRunErrorsAreJSONOnlyWithFormatJSON(t *testing.T) {
	env := newTestEnv(t) // no database: every store command exits 2

	_, _, errText := execCLI(t, env, "status", "--format", "table")
	if !strings.HasPrefix(errText, "error: ") {
		t.Errorf("table stderr = %q, want a plain \"error: ...\" line", errText)
	}

	code, _, errJSON := execCLI(t, env, "status", "--format", "json")
	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	got := decodeJSON[map[string]string](t, errJSON)
	if !strings.Contains(got["error"], "sentineld") {
		t.Errorf("JSON error = %q, want it to mention sentineld", got["error"])
	}
}

func TestRunInvalidConfigIsExit3(t *testing.T) {
	env := newTestEnv(t)
	code, _, errText := execCLI(t, env, "--config", env.dir+"/missing.toml", "status")
	if code != 3 {
		t.Errorf("exit code = %d, want 3 (stderr: %s)", code, errText)
	}
}
