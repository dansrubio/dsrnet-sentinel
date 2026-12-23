// modules/cmd/sentinel/gui.go
// The "sentinel gui" command: launch the native desktop GUI app.
// Usable by any user from a terminal or a desktop launcher; depends on spf13/cobra and modules/platform.
// This command only finds and starts the app binary; the app itself opens the store read-only.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// guiAppName is the native GUI binary that "sentinel gui" launches. It is a
// separate binary (built with `make app`) because a native toolkit needs CGO,
// while sentinel and sentineld stay CGO_ENABLED=0. It is a variable so tests
// can point the command at a missing or fake name.
var guiAppName = "dsrnet-sentinel-app"

// runGUIApp starts the GUI binary and waits for its window to close. It is a
// variable so tests can capture the launch instead of opening a window.
var runGUIApp = func(ctx context.Context, path string, args ...string) error {
	return platform.RunForeground(ctx, path, args...)
}

func newGuiCmd(g *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "gui",
		Short: "Open the native desktop GUI.",
		Long: `Open the native desktop GUI (a separate dsrnet-sentinel-app window).

The sidebar groups the sections into Monitoring, Traffic, Analysis and
Application; Application holds Settings (refresh, language, themes and data
source) and About. The window is available in Spanish and English and
refreshes itself from the store every second by default. It is read-only and
never starts sentineld: start the daemon first so there is data to show.
Close the window to stop it.

The app binary is built separately because a native GUI toolkit needs CGO,
while sentinel and sentineld stay CGO_ENABLED=0: run 'make app' first, then
'make install' to copy all the binaries you have built. sentinel looks for
the binary next to sentinel first and then in PATH. --format is ignored.

Exits with code 1 when the app binary is not found.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir := ""
			if exe, err := os.Executable(); err == nil {
				dir = filepath.Dir(exe)
			}
			path, err := findGUIApp(dir, guiAppName)
			if err != nil {
				return exitErr(exitGeneric, fmt.Errorf(
					"GUI app %q not found next to sentinel or in PATH (build it with 'make app'): %w",
					guiAppName, err))
			}
			var args []string
			if g.configPath != "" {
				args = append(args, "--config", g.configPath)
			}
			if err := runGUIApp(cmd.Context(), path, args...); err != nil {
				return exitErr(exitGeneric, fmt.Errorf("GUI app: %w", err))
			}
			return nil
		},
	}
}

// findGUIApp returns the GUI binary next to the sentinel executable (dir),
// falling back to a PATH lookup through modules/platform.
func findGUIApp(dir, name string) (string, error) {
	if runtime.GOOS == "windows" && !strings.HasSuffix(name, ".exe") {
		name += ".exe"
	}
	if dir != "" {
		candidate := filepath.Join(dir, name)
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate, nil
		}
	}
	return platform.LookPath(name)
}
