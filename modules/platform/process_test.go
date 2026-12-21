// modules/platform/process_test.go
// Tests for RunForeground against a trivial local command.
// Used by go test only; depends only on the standard library.
package platform

import (
	"context"
	"os/exec"
	"testing"
)

// RunForeground must return nil for a command that succeeds immediately.
// "true" is a shell builtin on Unix and a binary in Git's usr/bin on Windows;
// when neither exists the test skips instead of failing.
func TestRunForegroundTrue(t *testing.T) {
	path, err := exec.LookPath("true")
	if err != nil {
		t.Skipf("true not available: %v", err)
	}
	if err := RunForeground(context.Background(), path); err != nil {
		t.Errorf("RunForeground(true) = %v, want nil", err)
	}
}

func TestRunForegroundMissingBinary(t *testing.T) {
	err := RunForeground(context.Background(), "dsrnet-sentinel-no-such-binary")
	if err == nil {
		t.Error("RunForeground(missing) = nil, want an error")
	}
}
