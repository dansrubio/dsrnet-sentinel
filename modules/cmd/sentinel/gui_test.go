// modules/cmd/sentinel/gui_test.go
// Tests for "sentinel gui": the missing-app exit code and the launch itself; no window is ever opened here.
// Used by go test only; depends on the fixtures of common_test.go.
package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuiMissingAppIsExit1(t *testing.T) {
	env := newTestEnv(t)
	old := guiAppName
	guiAppName = "dsrnet-sentinel-app-missing-test"
	defer func() { guiAppName = old }()

	code, _, errText := execCLI(t, env, "gui")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr: %s)", code, errText)
	}
	if !strings.Contains(errText, guiAppName) {
		t.Errorf("stderr should name the missing app %q, got %q", guiAppName, errText)
	}
	if !strings.Contains(errText, "make app") {
		t.Errorf("stderr should say how to build the app ('make app'), got %q", errText)
	}
}

func TestFindGUIAppNextToExecutable(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake-gui-app")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake app: %v", err)
	}
	got, err := findGUIApp(dir, "fake-gui-app")
	if err != nil {
		t.Fatalf("findGUIApp: %v", err)
	}
	if got != fake {
		t.Errorf("findGUIApp = %q, want %q", got, fake)
	}
	if _, err := findGUIApp(dir, "dsrnet-sentinel-app-missing-test"); err == nil {
		t.Error("findGUIApp(missing) = nil error, want an error")
	}
}

func TestGuiLaunchesAppWithConfig(t *testing.T) {
	env := newTestEnv(t)
	dir := t.TempDir()
	fakeName := "fake-gui-app"
	if err := os.WriteFile(filepath.Join(dir, fakeName), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake app: %v", err)
	}
	t.Setenv("PATH", dir)

	oldName, oldRun := guiAppName, runGUIApp
	defer func() { guiAppName, runGUIApp = oldName, oldRun }()
	guiAppName = fakeName
	var gotPath string
	var gotArgs []string
	runGUIApp = func(_ context.Context, path string, args ...string) error {
		gotPath, gotArgs = path, args
		return nil
	}

	code, _, errText := execCLI(t, env, "gui")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	if !strings.HasSuffix(gotPath, fakeName) {
		t.Errorf("launched path = %q, want it to end with %q", gotPath, fakeName)
	}
	wantArgs := "--config " + env.cfgPath
	if len(gotArgs) != 2 || strings.Join(gotArgs, " ") != wantArgs {
		t.Errorf("launched args = %v, want [%s]", gotArgs, wantArgs)
	}
}
