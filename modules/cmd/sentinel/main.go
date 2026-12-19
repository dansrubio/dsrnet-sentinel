// modules/cmd/sentinel/main.go
// Entry point of the sentinel CLI: wires the root command, signals and exit codes.
// Usable by any user; depends on spf13/cobra, modules/cmdutil and the other files of this package.

// Command sentinel is the dsrnet-sentinel CLI. It reads the local store
// (read-only) that sentineld fills, and runs one-shot probes.
package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI with args (without the program name) and returns the
// process exit code. It is the only place that turns an error into an exit
// code, so tests can call it without terminating the test binary.
func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	root := newRootCmd(stdout, stderr)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}

	// Errors are plain text unless the user explicitly asked for JSON.
	format, perr := cmdutil.ParseFormat(root.PersistentFlags().Lookup("format").Value.String())
	if perr != nil {
		format = cmdutil.FormatTable
	}
	writeJSONError(stderr, format, err)

	var ce *CLIError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return 1
}
