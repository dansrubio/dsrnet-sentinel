// modules/platform/service_linux_test.go
// Tests for the pure helpers of the Linux service manager; systemctl is never run.
// Run by developers and CI on Linux; depends only on modules/platform.

//go:build linux

package platform

import (
	"context"
	"strings"
	"testing"
)

// Install and Uninstall are integration-only: they change the user's systemd
// state, so the manual smoke test in docs/INSTALL.md covers them.

func TestUnitPathsOfTheService(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	user, err := UserUnitPath(DefaultServiceName)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(user, ".config/systemd/user/sentineld.service") {
		t.Errorf("user unit path = %q", user)
	}
	if got := SystemUnitPath(DefaultServiceName); got != "/usr/lib/systemd/user/sentineld.service" {
		t.Errorf("system unit path = %q", got)
	}
}

func TestHasSystemctl(t *testing.T) {
	t.Logf("systemctl available: %v", hasSystemctl())
}

func TestStatusWithoutSystemd(t *testing.T) {
	if hasSystemctl() {
		t.Skip("systemctl is available")
	}
	st, err := NewLinuxServiceMgr().Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Running || st.Installed || !strings.Contains(st.Detail, "systemd") {
		t.Errorf("status = %+v, want not running and a detail that mentions systemd", st)
	}
}

func TestParseLinger(t *testing.T) {
	tests := map[string]bool{
		"Linger=yes\n": true,
		"Linger=no\n":  false,
		"":             false,
		"garbage":      false,
	}
	for in, want := range tests {
		if got := parseLinger(in); got != want {
			t.Errorf("parseLinger(%q) = %v, want %v", in, got, want)
		}
	}
}
