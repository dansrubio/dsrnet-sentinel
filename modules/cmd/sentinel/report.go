// modules/cmd/sentinel/report.go
// The "sentinel report" command: a Markdown or JSON document with status, probes, events and usage from the store.
// Usable by any user; depends on spf13/cobra, modules/report and the helpers in common.go.

package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/report"
)

// Values of --output.
const (
	outputMarkdown = "markdown"
	outputJSON     = "json"
)

func newReportCmd(g *globalFlags) *cobra.Command {
	var (
		output string
		window time.Duration
	)
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Generate a report document (Markdown or JSON) from the store.",
		Long: `Generate a report from the local store: the freshness of the data, the latest
rate of each interface, the latest result of each probe target, the events of
the last --window, and the usage of the current day and month with a projection
to the end of the month.

--output chooses the document format, markdown or json. It is independent of
the global --format flag, which this command does not use.

Exits with code 2 when the store has no metrics and no events.`,
		Example: `  sentinel report > report.md
  sentinel report --output json --window 168h`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := strings.ToLower(output)
			if out != outputMarkdown && out != outputJSON {
				return exitErr(exitGeneric, fmt.Errorf("invalid --output %q (want markdown or json)", output))
			}
			if window <= 0 {
				return exitErr(exitGeneric, fmt.Errorf("--window must be > 0, got %s", window))
			}
			cfg, paths, err := loadConfigAndPaths(cmd, g)
			if err != nil {
				return err
			}
			st, err := openStoreReadOnly(cfg, paths)
			if err != nil {
				return err
			}
			defer closeStore(st)

			now := time.Now().UTC()
			builder := report.NewBuilder(st.Reader(), cfg.ResolvedDBPath(paths),
				report.WithClock(func() time.Time { return now }),
				report.WithWindow(window),
				report.WithSchemaVersionFunc(st.SchemaVersion),
			)
			rep, err := builder.Build(cmd.Context())
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			if rep.Summary.LastMetricAt.IsZero() && len(rep.Events) == 0 && rep.OpenEvents == 0 {
				return errNoData("no data in store (has sentineld run?)")
			}

			if out == outputJSON {
				err = report.WriteJSON(cmd.OutOrStdout(), rep)
			} else {
				err = report.WriteMarkdown(cmd.OutOrStdout(), rep)
			}
			if err != nil {
				return exitErr(exitGeneric, errors.Join(errors.New("write output"), err))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&output, "output", outputMarkdown, "document format: markdown or json")
	cmd.Flags().DurationVar(&window, "window", report.DefaultWindow, "how far back the events section looks")
	return cmd
}
