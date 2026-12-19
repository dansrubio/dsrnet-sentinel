// modules/cmd/sentinel/status.go
// The "sentinel status" command: summary of the last observed network state from the store.
// Usable by any user; depends on spf13/cobra, modules/cmdutil, modules/store and the helpers in common.go.

package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

const (
	// defaultStaleAfter is the staleness limit when sample_interval is unset.
	defaultStaleAfter = 30 * time.Second
	// staleIntervals is how many sample intervals without a new metric make the daemon stale.
	staleIntervals = 5
	// statusEventsWindow is the period counted as "recent" events.
	statusEventsWindow = 24 * time.Hour
	// lastEventLookback bounds the search for the newest event.
	lastEventLookback = 30 * 24 * time.Hour
)

type ifaceStatus struct {
	Iface  string  `json:"iface"`
	RxRate float64 `json:"rx_rate"`
	TxRate float64 `json:"tx_rate"`
}

type pingStatus struct {
	Target string  `json:"target"`
	OK     float64 `json:"ok"`     // 1 or 0
	RTTMS  float64 `json:"rtt_ms"` // latest rtt_ms; 0 when unknown
}

type statusPayload struct {
	Now               time.Time     `json:"now"`
	LastMetricAt      *time.Time    `json:"last_metric_at"`
	LastEventAt       *time.Time    `json:"last_event_at,omitempty"`
	DaemonStale       bool          `json:"daemon_stale"`
	DaemonStaleReason string        `json:"daemon_stale_reason,omitempty"`
	Interfaces        []ifaceStatus `json:"interfaces"`
	Ping              []pingStatus  `json:"ping"`
	Events24h         int64         `json:"events_24h"`
	EventsOpen        int64         `json:"events_open"`
}

func newStatusCmd(g *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show a summary of the last observed network state.",
		Long: `Show the latest traffic rate of each interface, the latest result of each ping
target, how many events happened in the last 24 hours and how many are still open.

Rates are in bytes per second. The table and CSV formats list the interfaces;
use --format json for the complete summary, including ping targets.

daemon_stale is true when the newest metric is older than five sample intervals,
which usually means sentineld is not running.

Exits with code 2 when the store holds no data.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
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
			now := time.Now().UTC()
			reader := st.Reader()
			fail := func(err error) error { return exitErr(exitGeneric, err) }

			payload := statusPayload{
				Now:        now,
				Interfaces: make([]ifaceStatus, 0),
				Ping:       make([]pingStatus, 0),
			}

			// Newest metric of any kind.
			latest, err := reader.LatestMetrics(ctx, store.MetricFilter{Desc: true, Limit: 1})
			if err != nil {
				return fail(err)
			}
			if len(latest) > 0 {
				t := latest[0].Timestamp.UTC()
				payload.LastMetricAt = &t
			}

			// Ping targets: latest "ok" and latest "rtt_ms" of each.
			okMetrics, err := reader.LatestMetrics(ctx, store.MetricFilter{Source: "ping", Metric: "ok", Desc: true, Limit: 20})
			if err != nil {
				return fail(err)
			}
			rttMetrics, err := reader.LatestMetrics(ctx, store.MetricFilter{Source: "ping", Metric: "rtt_ms", Desc: true, Limit: 20})
			if err != nil {
				return fail(err)
			}
			rtt := newestByLabel(rttMetrics, "target")
			for target, m := range newestByLabel(okMetrics, "target") {
				payload.Ping = append(payload.Ping, pingStatus{Target: target, OK: m.Value, RTTMS: rtt[target].Value})
			}
			slices.SortFunc(payload.Ping, func(a, b pingStatus) int { return cmp.Compare(a.Target, b.Target) })

			// Interfaces: latest rx_rate and tx_rate of each.
			rxMetrics, err := reader.LatestMetrics(ctx, store.MetricFilter{Source: "iface", Metric: "rx_rate", Desc: true, Limit: 50})
			if err != nil {
				return fail(err)
			}
			txMetrics, err := reader.LatestMetrics(ctx, store.MetricFilter{Source: "iface", Metric: "tx_rate", Desc: true, Limit: 50})
			if err != nil {
				return fail(err)
			}
			rx, tx := newestByLabel(rxMetrics, "iface"), newestByLabel(txMetrics, "iface")
			names := make(map[string]struct{}, len(rx)+len(tx))
			for name := range rx {
				names[name] = struct{}{}
			}
			for name := range tx {
				names[name] = struct{}{}
			}
			for name := range names {
				payload.Interfaces = append(payload.Interfaces, ifaceStatus{Iface: name, RxRate: rx[name].Value, TxRate: tx[name].Value})
			}
			slices.SortFunc(payload.Interfaces, func(a, b ifaceStatus) int { return cmp.Compare(a.Iface, b.Iface) })

			// Events.
			if payload.Events24h, err = reader.CountEvents(ctx, store.EventFilter{Since: now.Add(-statusEventsWindow)}); err != nil {
				return fail(err)
			}
			if payload.EventsOpen, err = reader.CountEvents(ctx, store.EventFilter{OpenOnly: true}); err != nil {
				return fail(err)
			}
			// Events come oldest first and have no Desc option, so take the last of the recent ones.
			recent, err := reader.Events(ctx, store.EventFilter{Since: now.Add(-lastEventLookback)})
			if err != nil {
				return fail(err)
			}
			if len(recent) > 0 {
				t := recent[len(recent)-1].StartedAt.UTC()
				payload.LastEventAt = &t
			}

			// Staleness of the daemon, judged by its newest metric.
			if payload.LastMetricAt == nil {
				payload.DaemonStale, payload.DaemonStaleReason = true, "no data"
			} else {
				limit := staleIntervals * cfg.Daemon.SampleInterval.Std()
				if cfg.Daemon.SampleInterval.Std() <= 0 {
					limit = defaultStaleAfter
				}
				if age := now.Sub(*payload.LastMetricAt); age > limit {
					payload.DaemonStale = true
					payload.DaemonStaleReason = fmt.Sprintf("newest metric is %s old (limit %s)", cmdutil.FormatDuration(age), cmdutil.FormatDuration(limit))
				}
			}

			if payload.LastMetricAt == nil && payload.Events24h == 0 {
				return errNoData("no data in store (has sentineld run?)")
			}

			header := []string{"INTERFACE", "RX", "TX"}
			rows := make([][]string, 0, len(payload.Interfaces))
			for _, ifc := range payload.Interfaces {
				rows = append(rows, []string{ifc.Iface, fmt.Sprintf("%.0f", ifc.RxRate), fmt.Sprintf("%.0f", ifc.TxRate)})
			}

			if payload.DaemonStale && format != cmdutil.FormatJSON {
				// The JSON payload already carries this; table and CSV have no room for it.
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: data may be stale: %s\n", payload.DaemonStaleReason)
			}
			return render(cmd, format, header, rows, payload)
		},
	}
}
