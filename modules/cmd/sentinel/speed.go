// modules/cmd/sentinel/speed.go
// The "sentinel speed" command: latest rx/tx rate of each interface from the store.
// Usable by any user; depends on spf13/cobra, modules/cmdutil, modules/store and the helpers in common.go.

package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// defaultSpeedWindow is how far back "sentinel speed" looks for a rate.
const defaultSpeedWindow = 5 * time.Minute

type speedRow struct {
	Iface  string    `json:"iface"`
	RxRate float64   `json:"rx_rate"`
	TxRate float64   `json:"tx_rate"`
	At     time.Time `json:"at"`
}

type speedPayload struct {
	Window string     `json:"window"`
	Rows   []speedRow `json:"rows"`
}

func newSpeedCmd(g *globalFlags) *cobra.Command {
	var (
		iface  string
		window time.Duration
	)
	cmd := &cobra.Command{
		Use:   "speed",
		Short: "Show latest rx/tx rates per interface.",
		Long: `Show the most recent receive (RX) and transmit (TX) rate of each network
interface, in bytes per second, taken from the samples sentineld stored within
--window.

Exits with code 2 when there is no sample in the window.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			if window <= 0 {
				return exitErr(exitGeneric, fmt.Errorf("--window must be greater than 0, got %s", window))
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

			ctx := cmd.Context()
			since := time.Now().UTC().Add(-window)
			reader := st.Reader()

			rxMetrics, err := reader.LatestMetrics(ctx, store.MetricFilter{Source: "iface", Metric: "rx_rate", Since: since, Desc: true, Limit: 200})
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			txMetrics, err := reader.LatestMetrics(ctx, store.MetricFilter{Source: "iface", Metric: "tx_rate", Since: since, Desc: true, Limit: 200})
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			rx, tx := newestByLabel(rxMetrics, "iface"), newestByLabel(txMetrics, "iface")

			names := make(map[string]struct{}, len(rx)+len(tx))
			for name := range rx {
				if iface == "" || name == iface {
					names[name] = struct{}{}
				}
			}
			for name := range tx {
				if iface == "" || name == iface {
					names[name] = struct{}{}
				}
			}
			if len(names) == 0 {
				if iface != "" {
					return errNoData(fmt.Sprintf("no speed data for interface %q in last %s", iface, window))
				}
				return errNoData(fmt.Sprintf("no speed data in last %s", window))
			}

			payload := speedPayload{Window: window.String(), Rows: make([]speedRow, 0, len(names))}
			for name := range names {
				row := speedRow{Iface: name, RxRate: rx[name].Value, TxRate: tx[name].Value}
				// The row is as recent as the newer of its two samples.
				row.At = rx[name].Timestamp
				if t := tx[name].Timestamp; t.After(row.At) {
					row.At = t
				}
				row.At = row.At.UTC()
				payload.Rows = append(payload.Rows, row)
			}
			slices.SortFunc(payload.Rows, func(a, b speedRow) int { return cmp.Compare(a.Iface, b.Iface) })

			header := []string{"IFACE", "RX (B/s)", "TX (B/s)", "AT"}
			rows := make([][]string, 0, len(payload.Rows))
			for _, r := range payload.Rows {
				rows = append(rows, []string{r.Iface, fmt.Sprintf("%.0f", r.RxRate), fmt.Sprintf("%.0f", r.TxRate), r.At.Format(time.RFC3339)})
			}
			return render(cmd, format, header, rows, payload)
		},
	}
	cmd.Flags().StringVar(&iface, "iface", "", "show only this interface")
	cmd.Flags().DurationVar(&window, "window", defaultSpeedWindow, "how far back to look for samples")
	return cmd
}
