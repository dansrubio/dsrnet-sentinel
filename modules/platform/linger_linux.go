// modules/platform/linger_linux.go
// Reports whether systemd "linger" is enabled for the current user (advisory; never changes it).
// Used by the daemon subcommand of modules/cmd/sentinel; depends on loginctl and the standard library.

//go:build linux

package platform

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"time"
)

// lingerTimeout bounds the loginctl call.
const lingerTimeout = 3 * time.Second

// LingerEnabled reports whether the current user's services keep running after
// logout. It is advisory: a missing loginctl or a failed call means false, not
// an error, so it never blocks the caller. It never changes the linger state.
func LingerEnabled(ctx context.Context) (bool, error) {
	if _, err := exec.LookPath("loginctl"); err != nil {
		return false, nil
	}
	name := os.Getenv("USER")
	if name == "" {
		u, err := user.Current()
		if err != nil {
			return false, nil
		}
		name = u.Username
	}
	ctx, cancel := context.WithTimeout(ctx, lingerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "loginctl", "show-user", name, "--property=Linger") //nolint:gosec // fixed binary
	out, err := cmd.Output()
	if err != nil {
		return false, nil
	}
	return parseLinger(string(out)), nil
}

// parseLinger reports whether out, the output of loginctl, has "Linger=yes".
func parseLinger(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "Linger=yes" {
			return true
		}
	}
	return false
}
