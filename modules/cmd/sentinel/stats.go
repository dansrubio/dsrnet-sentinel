// modules/cmd/sentinel/stats.go
// The "sentinel stats" command: historical traffic, probes, events and peaks in minute/hour/day buckets.
// Usable by any user; depends on spf13/cobra, modules/stats, modules/domain and the helpers in common.go.

package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/stats"
)

func newStatsCmd(g *globalFlags) *cobra.Command {
	var (
		granularity string
		window      time.Duration
	)
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Show historical traffic, probe and event statistics with peaks.",
		Long: `Summarize the store in minute, hour or day buckets over the last --window:
interface traffic (bytes from counters and rates), ping/DNS/HTTP probes,
events, per-interface and per-destination breakdowns, and peaks.

The window ends at the end of the current UTC bucket, so the last bucket may be
incomplete. --window must be a positive multiple of one bucket of
--granularity and the result may hold at most 1000 buckets.

With --format table (the default on a terminal) the output is one compact row
per bucket. --format csv writes the same full bucket columns as the GUI CSV
export, and --format json writes the complete snapshot including breakdowns
and peaks.

Exits with code 2 when the window has no traffic, probe samples or events.`,
		Example: `  sentinel stats --granularity minute --window 1h
  sentinel stats --granularity hour --window 24h --format json
  sentinel stats --granularity day --window 720h --format csv > stats.csv`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			gran := stats.Granularity(strings.ToLower(strings.TrimSpace(granularity)))
			if !gran.Valid() {
				return exitErr(exitGeneric, fmt.Errorf(
					"invalid --granularity %q (want minute, hour or day)", granularity))
			}
			if window <= 0 {
				return exitErr(exitGeneric, fmt.Errorf("--window must be > 0, got %s", window))
			}
			size := gran.Duration()
			if window%size != 0 {
				return exitErr(exitGeneric, fmt.Errorf(
					"--window %s must be a multiple of one %s bucket", window, gran))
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
			to := domain.Bucket(now, size).Add(size)
			from := to.Add(-window)
			snap, err := stats.Compute(cmd.Context(), st.Reader(), stats.Request{
				Granularity: gran, From: from, To: to, Now: now,
			})
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			if snap.Empty() {
				return errNoData(fmt.Sprintf("no traffic, probes or events in the last %s", window))
			}

			out := cmd.OutOrStdout()
			switch format {
			case cmdutil.FormatCSV:
				if err := stats.WriteCSV(out, snap); err != nil {
					return exitErr(exitGeneric, fmt.Errorf("write output: %w", err))
				}
			case cmdutil.FormatJSON:
				if err := stats.WriteJSON(out, snap); err != nil {
					return exitErr(exitGeneric, fmt.Errorf("write output: %w", err))
				}
			default:
				header, rows := statsTable(snap)
				if err := cmdutil.RenderTable(out, header, rows); err != nil {
					return exitErr(exitGeneric, fmt.Errorf("write output: %w", err))
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&granularity, "granularity", string(stats.Hour),
		"bucket size: minute, hour or day")
	cmd.Flags().DurationVar(&window, "window", 24*time.Hour,
		"how far back the history goes (a multiple of the bucket size)")
	return cmd
}

// statsTable returns the compact table header and rows of the buckets.
func statsTable(s stats.Snapshot) ([]string, [][]string) {
	header := []string{
		"START", "END", "COMPLETE", "RX", "TX", "RX_MAX", "TX_MAX",
		"PING", "PING_OK", "PING_AVG_MS",
		"DNS", "DNS_OK", "DNS_AVG_MS",
		"HTTP", "HTTP_OK", "HTTP_AVG_MS",
		"EVENTS",
	}
	rows := make([][]string, 0, len(s.Buckets))
	for _, b := range s.Buckets {
		rows = append(rows, []string{
			b.Start.UTC().Format(time.RFC3339), b.End.UTC().Format(time.RFC3339),
			strconv.FormatBool(b.Complete),
			strconv.FormatUint(b.RxBytes, 10), strconv.FormatUint(b.TxBytes, 10),
			fmt.Sprintf("%.1f", b.RxRateMax), fmt.Sprintf("%.1f", b.TxRateMax),
			strconv.FormatInt(b.PingSamples, 10), strconv.FormatInt(b.PingOK, 10),
			fmt.Sprintf("%.1f", b.PingAvgMS),
			strconv.FormatInt(b.DNSSamples, 10), strconv.FormatInt(b.DNSOK, 10),
			fmt.Sprintf("%.1f", b.DNSAvgMS),
			strconv.FormatInt(b.HTTPSamples, 10), strconv.FormatInt(b.HTTPOK, 10),
			fmt.Sprintf("%.1f", b.HTTPAvgMS),
			strconv.Itoa(b.Events),
		})
	}
	return header, rows
}
