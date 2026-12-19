// modules/cmd/sentinel/common.go
// Helpers shared by the sentinel commands: config and paths, read-only store, errors on stderr.
// Usable by any user; depends on spf13/cobra, modules/cmdutil, modules/config, modules/platform and modules/store.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/config"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// loadConfigAndPaths detects the platform and loads the configuration: the
// file given with --config, or config.toml in the XDG configuration directory.
//
// An explicit --config that does not exist is an error (exit 3), unlike the
// implicit lookup, where a missing file just means "use the defaults".
func loadConfigAndPaths(cmd *cobra.Command, g *globalFlags) (config.Config, platform.Paths, error) {
	prov, err := platform.Detect(cmd.Context())
	if err != nil {
		return config.Config{}, nil, exitErr(exitGeneric, err)
	}
	p := prov.Paths
	if p == nil {
		return config.Config{}, nil, exitErr(exitGeneric, errors.New("platform: no application directories available"))
	}

	var cfg config.Config
	if g.configPath != "" {
		if _, statErr := os.Stat(g.configPath); statErr != nil {
			if errors.Is(statErr, fs.ErrNotExist) {
				return config.Config{}, nil, errConfig(fmt.Errorf("config: %q: file not found", g.configPath))
			}
			return config.Config{}, nil, errConfig(fmt.Errorf("config: %q: %w", g.configPath, statErr))
		}
		cfg, err = config.Load(g.configPath)
	} else {
		cfg, err = config.LoadWithPaths(p)
	}
	if err != nil {
		return config.Config{}, nil, errConfig(err)
	}
	return cfg, p, nil
}

// openStoreReadOnly opens the database named by the configuration, read-only.
// A missing database is exit 2 ("no data"); any other failure is exit 1.
func openStoreReadOnly(cfg config.Config, p platform.Paths) (*store.Store, error) {
	path := cfg.ResolvedDBPath(p)
	st, err := store.OpenReadOnly(path)
	if err == nil {
		return st, nil
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		// The store error already names the path.
		return nil, exitErr(exitNoData, fmt.Errorf("%w (has sentineld run yet?)", err))
	case errors.Is(err, store.ErrSchemaTooNew):
		return nil, exitErr(exitGeneric, fmt.Errorf("%w (upgrade sentinel to match sentineld)", err))
	}
	return nil, exitErr(exitGeneric, err)
}

// closeStore closes st. The store is read-only, so there is nothing to flush
// and a failure to close is ignored.
func closeStore(st *store.Store) {
	if st != nil {
		_ = st.Close()
	}
}

// newestByLabel keeps, for each value of label, the first metric of ms that has
// it. ms must be ordered newest first (store.MetricFilter with Desc set), so
// the metric kept is the latest one. Metrics without the label are skipped.
func newestByLabel(ms []domain.Metric, label string) map[string]domain.Metric {
	out := make(map[string]domain.Metric)
	for _, m := range ms {
		key, ok := m.Labels[label]
		if !ok {
			continue
		}
		if _, seen := out[key]; !seen {
			out[key] = m
		}
	}
	return out
}

// render writes the result of a command to its stdout in the given format.
func render(cmd *cobra.Command, format cmdutil.Format, header []string, rows [][]string, payload any) error {
	if err := cmdutil.Render(cmd.OutOrStdout(), format, header, rows, payload); err != nil {
		return exitErr(exitGeneric, fmt.Errorf("write output: %w", err))
	}
	return nil
}

// isTerminal reports whether w is a terminal. Anything that is not an
// *os.File, such as the buffers used in tests, is not.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && cmdutil.IsTTY(f)
}

// writeJSONError prints err on stderr: {"error": "..."} when format is
// FormatJSON, "error: ..." otherwise. Write failures are ignored, since there
// is nowhere left to report them.
func writeJSONError(stderr io.Writer, format cmdutil.Format, err error) {
	if format == cmdutil.FormatJSON {
		data, mErr := json.Marshal(map[string]string{"error": err.Error()})
		if mErr == nil {
			_, _ = fmt.Fprintf(stderr, "%s\n", data)
			return
		}
	}
	_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
}
