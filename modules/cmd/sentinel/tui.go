// modules/cmd/sentinel/tui.go
// The "sentinel tui" command: launch the interactive, read-only terminal UI.
// Usable by any user from a terminal; depends on spf13/cobra, bubbletea, modules/tui and common.go. It opens the store read-only.

package main

import (
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/tui"
)

const (
	tuiDefaultInterval = 2 * time.Second
	tuiMaxInterval     = 60 * time.Second
	tuiDefaultWindow   = 24 * time.Hour
)

func newTuiCmd(g *globalFlags) *cobra.Command {
	var interval, window time.Duration
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Launch the interactive terminal UI (read-only).",
		Long: `Launch an interactive terminal UI with six tabs: Summary, Network,
Diagnostics, Devices, Usage and Alerts. It reads the store that sentineld
fills, read-only, and refreshes it every --interval; press r to refresh now.

Keys: tab/shift+tab or 1-6 switch tabs, up/down or j/k scroll, ? shows help,
q or ctrl+c quits. --format is ignored: the TUI is not a table renderer.

The TUI never starts sentineld. Exits with code 2 when the store does not exist.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Validate before touching config or store: cheap and testable.
			if interval <= 0 || interval > tuiMaxInterval {
				return exitErr(exitGeneric, fmt.Errorf("--interval must be greater than 0 and at most %s", tuiMaxInterval))
			}
			if window <= 0 {
				return exitErr(exitGeneric, errors.New("--window must be greater than 0"))
			}

			cfg, p, err := loadConfigAndPaths(cmd, g)
			if err != nil {
				return err
			}
			st, err := openStoreReadOnly(cfg, p)
			if err != nil {
				return err
			}
			defer closeStore(st)

			m, err := tui.NewModel(tui.Options{
				Reader:    st.Reader(),
				StorePath: cfg.ResolvedDBPath(p),
				Interval:  interval,
				Window:    window,
			})
			if err != nil {
				return exitErr(exitGeneric, err)
			}

			// Bubble Tea owns the real terminal; cobra's writers are not used.
			prog := tea.NewProgram(m, tea.WithAltScreen())
			if _, err := prog.Run(); err != nil {
				return exitErr(exitGeneric, err)
			}
			return nil
		},
	}
	cmd.Flags().DurationVar(&interval, "interval", tuiDefaultInterval, "refresh interval (greater than 0, at most 60s)")
	cmd.Flags().DurationVar(&window, "window", tuiDefaultWindow, "time window of the recent events in the Alerts tab")
	return cmd
}
