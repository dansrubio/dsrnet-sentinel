// modules/cmd/sentinel/root.go
// Root command of the sentinel CLI: global flags, --format handling and typed exit-code errors.
// Usable by any user; depends on spf13/cobra, modules/cmdutil and the sibling command files.

package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
)

// Exit codes of the CLI (design rule 10).
const (
	exitGeneric = 1 // any other error
	exitNoData  = 2 // the query returned no rows where data was expected
	exitConfig  = 3 // invalid configuration
	exitNetwork = 4 // a probe could not be attempted
)

// CLIError is an error that carries the process exit code.
type CLIError struct {
	Code int
	Err  error
}

// Error returns the message of the wrapped error.
func (e *CLIError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error, for errors.Is and errors.As.
func (e *CLIError) Unwrap() error { return e.Err }

// exitErr wraps err so that run exits with code.
func exitErr(code int, err error) error { return &CLIError{Code: code, Err: err} }

// errNoData is the exit-2 error: the store has nothing to show.
func errNoData(msg string) error { return exitErr(exitNoData, errors.New(msg)) }

// errConfig is the exit-3 error: the configuration is invalid.
func errConfig(err error) error { return exitErr(exitConfig, err) }

// errNetwork is the exit-4 error: the probe could not be attempted.
func errNetwork(err error) error { return exitErr(exitNetwork, err) }

// globalFlags holds the persistent flags of the root command.
type globalFlags struct {
	configPath string
	format     string
	noHeader   bool // reserved; not used yet
}

// newRootCmd builds the command tree. Everything the commands print goes to
// stdout or stderr, never to os.Stdout or os.Stderr directly.
func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	g := &globalFlags{}

	root := &cobra.Command{
		Use:   "sentinel",
		Short: "Query dsrnet-sentinel's local store and probe targets.",
		Long: `sentinel reads the telemetry that the sentineld daemon stores on this machine
and runs one-shot probes.

It is read-only by default: it opens the SQLite store read-only and never
writes to it. Start sentineld first so there is data to show.

The devices command lists the machines seen on the LAN by recent scans, and
wol sends a Wake-on-LAN magic packet to a MAC address.

The geo command shows the geolocation cached by sentineld (or a fresh lookup
with geo --live); it needs privacy.public_ip or privacy.geo in the config.

The tui command opens an interactive, read-only terminal UI with six tabs.

The gui command opens the native desktop GUI app (built with 'make app').

The daemon command installs, uninstalls and inspects the systemd user unit that
keeps sentineld running; it does not read the store.

Output is a table on a terminal and JSON in a pipe; choose another with --format.
Exit codes: 0 ok, 1 error, 2 no data, 3 invalid config, 4 network error.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		// Runs before every subcommand, so a bad --format fails before any work.
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
			if _, err := cmdutil.ParseFormat(g.format); err != nil {
				return exitErr(exitGeneric, fmt.Errorf("invalid --format %q (want auto, table, json or csv)", g.format))
			}
			return nil
		},
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetVersionTemplate("sentinel {{.Version}}\n")

	root.PersistentFlags().StringVar(&g.configPath, "config", "", "path to config.toml (default: the XDG configuration directory)")
	root.PersistentFlags().StringVar(&g.format, "format", "auto", "output format: auto, table, json or csv")

	root.AddCommand(
		newStatusCmd(g),
		newSpeedCmd(g),
		newEventsCmd(g),
		newPingCmd(g),
		newUsageCmd(g),
		newStatsCmd(g),
		newReportCmd(g),
		newDevicesCmd(g),
		newWolCmd(g),
		newGeoCmd(g),
		newTuiCmd(g),
		newGuiCmd(g),
		newDaemonCmd(),
	)
	return root
}

// formatFor returns the output format chosen with --format, with "auto"
// resolved: a table when the command's stdout is a terminal, JSON otherwise.
func formatFor(cmd *cobra.Command) (cmdutil.Format, error) {
	format, err := cmdutil.ParseFormat(cmd.Flag("format").Value.String())
	if err != nil {
		return "", exitErr(exitGeneric, err)
	}
	return cmdutil.Resolve(format, isTerminal(cmd.OutOrStdout())), nil
}
