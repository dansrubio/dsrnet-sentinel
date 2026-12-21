// modules/platform/service_linux.go
// Linux ServiceMgr that installs sentineld as a systemd --user unit through systemctl.
// Used by registry_linux.go; depends on systemd_unit.go and the standard library (os/exec lives here by design).

//go:build linux

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	// installTimeout bounds the whole of Install and Uninstall.
	installTimeout = 15 * time.Second
	// statusTimeout bounds the whole of Status.
	statusTimeout = 5 * time.Second
	// maxCmdOutput is how much command output an error message keeps.
	maxCmdOutput = 512
)

// LinuxServiceMgr manages sentineld as a systemd --user service. It never
// calls sudo and never needs root.
type LinuxServiceMgr struct{}

// NewLinuxServiceMgr returns the service manager of Linux.
func NewLinuxServiceMgr() *LinuxServiceMgr { return &LinuxServiceMgr{} }

var _ ServiceMgr = (*LinuxServiceMgr)(nil)

func hasSystemctl() bool {
	_, err := exec.LookPath("systemctl")
	return err == nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// runSystemctl runs "systemctl --user args...". The output is returned even
// when the command fails, because is-enabled and is-active answer on stdout
// with a non-zero exit code.
func runSystemctl(ctx context.Context, args ...string) (string, error) {
	return runCmd(ctx, "systemctl", append([]string{"--user"}, args...)...)
}

// runCmd runs name with args and returns its combined output. A failure is
// wrapped with the command line and the first bytes of the output.
func runCmd(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // fixed binaries, no shell
	text := string(out)
	if err != nil {
		detail := strings.TrimSpace(text)
		if len(detail) > maxCmdOutput {
			detail = detail[:maxCmdOutput]
		}
		return text, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, detail)
	}
	return text, nil
}

// Install writes the unit file of spec under ~/.config/systemd/user, reloads
// systemd and enables and starts the service. It is idempotent.
//
// If the service fails to start, the unit file stays written: the error says
// so, and a later Install or Uninstall brings the system back to a known state.
func (m *LinuxServiceMgr) Install(ctx context.Context, spec ServiceSpec) error {
	if !hasSystemctl() {
		return fmt.Errorf("install service: %w: systemd not available", ErrNotSupported)
	}
	name := spec.withDefaults().Name
	unitPath, err := UserUnitPath(name)
	if err != nil {
		return fmt.Errorf("install service: %w", err)
	}
	content := spec.UnitContent
	if content == "" {
		content = RenderSystemdUnit(spec)
	}
	//nolint:gosec // systemd --user must be able to read the unit; 0o755 is required by the phase spec
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		return fmt.Errorf("install service: %w", err)
	}
	//nolint:gosec // the unit holds no secrets; 0o644 is required by the phase spec
	if err := os.WriteFile(unitPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("install service: write unit: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	if _, err := runSystemctl(ctx, "daemon-reload"); err != nil {
		return fmt.Errorf("install service: %w", err)
	}
	if _, err := runSystemctl(ctx, "enable", "--now", name+".service"); err != nil {
		return fmt.Errorf("install service: unit written to %s but not started: %w", unitPath, err)
	}
	return nil
}

// Uninstall stops and disables the service, removes the user unit file and
// reloads systemd. It succeeds when the service is not installed.
func (m *LinuxServiceMgr) Uninstall(ctx context.Context) error {
	if !hasSystemctl() {
		return fmt.Errorf("uninstall service: %w: systemd not available", ErrNotSupported)
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()

	unit := DefaultServiceName + ".service"
	if _, err := runSystemctl(ctx, "disable", "--now", unit); err != nil &&
		!strings.Contains(err.Error(), "not loaded") &&
		!strings.Contains(err.Error(), "Failed to disable unit") {
		return fmt.Errorf("uninstall service: %w", err)
	}
	unitPath, err := UserUnitPath(DefaultServiceName)
	if err != nil {
		return fmt.Errorf("uninstall service: %w", err)
	}
	if err := os.Remove(unitPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("uninstall service: %w", err)
	}
	if _, err := runSystemctl(ctx, "daemon-reload"); err != nil {
		return fmt.Errorf("uninstall service: %w", err)
	}
	return nil
}

// Status reports whether the unit is installed, enabled and running. A host
// without systemd is not an error: the status just says so.
func (m *LinuxServiceMgr) Status(ctx context.Context) (ServiceStatus, error) {
	if !hasSystemctl() {
		return ServiceStatus{Detail: "systemd unavailable"}, nil
	}
	userUnit, err := UserUnitPath(DefaultServiceName)
	if err != nil {
		return ServiceStatus{}, fmt.Errorf("service status: %w", err)
	}
	sysUnit := SystemUnitPath(DefaultServiceName)
	userFound, sysFound := fileExists(userUnit), fileExists(sysUnit)
	if !userFound && !sysFound {
		return ServiceStatus{Detail: "unit not installed"}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	unit := DefaultServiceName + ".service"
	// A non-zero exit means "disabled" or "inactive", which is a valid answer.
	enabled, enabledErr := runSystemctl(ctx, "is-enabled", unit)
	active, activeErr := runSystemctl(ctx, "is-active", unit)

	st := ServiceStatus{
		Installed: true,
		Enabled:   enabledErr == nil && strings.TrimSpace(enabled) == "enabled",
		Running:   activeErr == nil && strings.TrimSpace(active) == "active",
	}
	st.Detail = fmt.Sprintf("user unit: %s; system unit: %s", presence(userFound), presence(sysFound))
	if strings.Contains(enabled+active, "Failed to connect to bus") {
		st.Detail += "; systemd user session unavailable"
	}
	return st, nil
}

func presence(found bool) string {
	if found {
		return "present"
	}
	return "absent"
}
