// modules/platform/systemd_unit_test.go
// Tests for RenderSystemdUnit, DefaultServiceSpec and the unit file paths.
// Run by developers and CI on every platform; depends only on modules/platform.

package platform

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderSystemdUnitFullSpec(t *testing.T) {
	got := RenderSystemdUnit(ServiceSpec{
		Name:        "sentineld",
		Description: "custom description",
		ExecStart:   "/opt/sentinel/sentineld",
		Args:        []string{"--foreground", "--config", "/etc/s.toml"},
		After:       []string{"network.target", "dbus.socket"},
		Wants:       []string{"network.target"},
		Restart:     "always",
		RestartSec:  9,
		WantedBy:    "multi-user.target",
	})
	want := `[Unit]
Description=custom description
After=network.target dbus.socket
Wants=network.target

[Service]
Type=simple
ExecStart=/opt/sentinel/sentineld --foreground --config /etc/s.toml
Restart=always
RestartSec=9
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
`
	if got != want {
		t.Errorf("unit mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderSystemdUnitDefaults(t *testing.T) {
	got := RenderSystemdUnit(ServiceSpec{ExecStart: "/usr/bin/sentineld"})
	for _, want := range []string{
		"Description=dsrnet-sentinel network observability daemon\n",
		"After=network-online.target\n",
		"Wants=network-online.target\n",
		"ExecStart=/usr/bin/sentineld --foreground\n",
		"Restart=on-failure\n",
		"RestartSec=5\n",
		"WantedBy=default.target\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("unit does not contain %q:\n%s", want, got)
		}
	}
}

func TestRenderSystemdUnitEndsWithOneNewline(t *testing.T) {
	got := RenderSystemdUnit(DefaultServiceSpec("/usr/bin/sentineld"))
	if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
		t.Errorf("unit must end with exactly one newline, got %q", got[len(got)-10:])
	}
}

func TestRenderSystemdUnitQuotesPathsWithSpaces(t *testing.T) {
	got := RenderSystemdUnit(DefaultServiceSpec("/home/a b/sentineld"))
	if !strings.Contains(got, `ExecStart="/home/a b/sentineld" --foreground`) {
		t.Errorf("path with a space is not quoted:\n%s", got)
	}
}

func TestDefaultServiceSpec(t *testing.T) {
	spec := DefaultServiceSpec("/usr/bin/sentineld")
	if spec.Name != "sentineld" || spec.ExecStart != "/usr/bin/sentineld" {
		t.Errorf("spec = %+v, want Name sentineld and ExecStart /usr/bin/sentineld", spec)
	}
	if len(spec.Args) != 1 || spec.Args[0] != "--foreground" {
		t.Errorf("Args = %v, want [--foreground]", spec.Args)
	}
	if spec.UnitContent != "" {
		t.Errorf("UnitContent = %q, want it empty", spec.UnitContent)
	}
}

func TestUserUnitPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one

	got, err := UserUnitPath("sentineld")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".config", "systemd", "user", "sentineld.service")
	if got != want {
		t.Errorf("UserUnitPath = %q, want %q", got, want)
	}
	for _, bad := range []string{"", "..", "a/b", `a\b`} {
		if _, err := UserUnitPath(bad); err == nil {
			t.Errorf("UserUnitPath(%q) returned no error", bad)
		}
	}
}

func TestSystemUnitPath(t *testing.T) {
	if got, want := SystemUnitPath("sentineld"), "/usr/lib/systemd/user/sentineld.service"; got != want {
		t.Errorf("SystemUnitPath = %q, want %q", got, want)
	}
}
