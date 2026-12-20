// modules/cmd/sentinel/usage.go
// The "sentinel usage" command: bytes received and sent per interface during the current day or month.
// Usable by any user; depends on spf13/cobra, modules/usage and the helpers in common.go.

package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

type bucketRow struct {
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Iface    string    `json:"iface"`
	RxBytes  uint64    `json:"rx_bytes"`
	TxBytes  uint64    `json:"tx_bytes"`
	Complete bool      `json:"complete"`
}

type usagePayload struct {
	Period  string      `json:"period"`
	From    time.Time   `json:"from"`
	To      time.Time   `json:"to"`
	Iface   string      `json:"iface,omitempty"`
	TotalRx uint64      `json:"total_rx_bytes"`
	TotalTx uint64      `json:"total_tx_bytes"`
	Buckets []bucketRow `json:"buckets"`
}

func newUsageCmd(g *globalFlags) *cobra.Command {
	var (
		period string
		iface  string
	)
	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Show per-interface consumption for the current day or month.",
		Long: `Show how many bytes each interface received (RX) and sent (TX) during the
current UTC day or month, from the byte counters that sentineld stores.

The result has one row per interface and day. For --period day that is today;
for --period month, every day of the month that has data. COMPLETE is false for
a day that is not over yet. Values are exact byte counts in every format.

Counter resets, such as a reboot, are not counted, and neither is the traffic
between the last sample before a reset and the first one after it.

Exits with code 2 when there is no usage data in the period.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			p := usage.Period(strings.ToLower(period))
			if !p.Valid() {
				return exitErr(exitGeneric, fmt.Errorf("invalid --period %q (want day or month)", period))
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

			res, err := usage.Query(cmd.Context(), st.Reader(), p, iface, time.Now().UTC())
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			if len(res.Buckets) == 0 {
				return errNoData(fmt.Sprintf("no usage data for the current %s", p))
			}

			payload := usagePayload{
				Period:  string(res.Period),
				From:    res.From.UTC(),
				To:      res.To.UTC(),
				Iface:   res.Iface,
				TotalRx: res.TotalRx,
				TotalTx: res.TotalTx,
				Buckets: make([]bucketRow, 0, len(res.Buckets)),
			}
			header := []string{"START", "END", "IFACE", "RX", "TX", "COMPLETE"}
			rows := make([][]string, 0, len(res.Buckets))
			for _, b := range res.Buckets {
				row := bucketRow{
					Start: b.Start.UTC(), End: b.End.UTC(), Iface: b.Iface,
					RxBytes: b.RxBytes, TxBytes: b.TxBytes, Complete: b.Complete,
				}
				payload.Buckets = append(payload.Buckets, row)
				rows = append(rows, []string{
					row.Start.Format(time.RFC3339), row.End.Format(time.RFC3339), row.Iface,
					fmt.Sprint(row.RxBytes), fmt.Sprint(row.TxBytes), fmt.Sprint(row.Complete),
				})
			}
			return render(cmd, format, header, rows, payload)
		},
	}
	cmd.Flags().StringVar(&period, "period", string(usage.PeriodDay), "period to show: day or month")
	cmd.Flags().StringVar(&iface, "iface", "", "show only this interface")
	return cmd
}
