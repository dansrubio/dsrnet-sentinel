// modules/cmd/sentinel/daemon.go
// The "sentinel daemon" command group and the helpers shared by its install, uninstall and status commands.
// Usable by any user; depends on spf13/cobra, modules/cmdutil and modules/platform (no shell-outs here by design).

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// appDirName is the directory name of the application under the XDG cache
// directory. platform.Paths already ends with it; purge checks it before it
// removes a directory recursively.
const appDirName = "dsrnet-sentinel"

// newDaemonCmd builds "sentinel daemon", the group that manages the systemd
// user unit of sentineld. Unlike the query commands it never opens the store
// and never loads the configuration.
func newDaemonCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Manage the dsrnet-sentinel systemd user unit.",
		Long: `Install, uninstall, or inspect the systemd --user unit that keeps sentineld
running in the background. Requires systemd; on systems without it, run
sentineld manually with --foreground.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(
		newDaemonInstallCmd(),
		newDaemonUninstallCmd(),
		newDaemonStatusCmd(),
	)
	return cmd
}

// detectServiceProvider detects the platform and checks that it can manage the service.
func detectServiceProvider(cmd *cobra.Command) (platform.Provider, error) {
	prov, err := platform.Detect(cmd.Context())
	if err != nil {
		return platform.Provider{}, exitErr(exitGeneric, err)
	}
	if prov.ServiceMgr == nil || prov.Paths == nil {
		return platform.Provider{}, exitErr(exitGeneric, errors.New("platform: service management is not available"))
	}
	return prov, nil
}

// sentineldName is the file name of the daemon binary on this operating system.
func sentineldName() string {
	if runtime.GOOS == "windows" {
		return "sentineld.exe"
	}
	return "sentineld"
}

// findSentineldBinary looks for sentineld next to the running sentinel binary
// (symlinks resolved) and then in PATH. The result is an absolute path.
func findSentineldBinary() (string, error) {
	name := sentineldName()
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			candidate := filepath.Join(filepath.Dir(resolved), name)
			if fileExists(candidate) {
				return candidate, nil
			}
		}
	}
	if found, err := platform.LookPath(name); err == nil {
		if abs, err := filepath.Abs(found); err == nil {
			return abs, nil
		}
	}
	return "", errors.New("sentineld binary not found next to sentinel nor in PATH; use --binary")
}

// fileExists reports whether path is an existing regular file (or a symlink to one).
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// kvRows turns alternating keys and values into the rows of a two-column table.
func kvRows(pairs ...string) [][]string {
	rows := make([][]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		rows = append(rows, []string{pairs[i], pairs[i+1]})
	}
	return rows
}

// yesNo formats b for a table cell.
func yesNo(b bool) string { return strconv.FormatBool(b) }

// daemonHeader is the header of the key/value tables of the daemon commands.
var daemonHeader = []string{"FIELD", "VALUE"}

// userUnitPathOf returns the per-user unit path, as an exit-1 error on failure.
func userUnitPathOf() (string, error) {
	path, err := platform.UserUnitPath(platform.DefaultServiceName)
	if err != nil {
		return "", exitErr(exitGeneric, fmt.Errorf("unit path: %w", err))
	}
	return path, nil
}
