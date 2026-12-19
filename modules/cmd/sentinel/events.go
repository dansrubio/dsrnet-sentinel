// modules/cmd/sentinel/events.go
// The "sentinel events" command: lists events from the store with filters.
// Usable by any user; depends on spf13/cobra, modules/cmdutil, modules/domain, modules/store and the helpers in common.go.

package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// defaultEventsLimit is the default number of events shown.
const defaultEventsLimit = 100

type eventRow struct {
	ID        int64           `json:"id"`
	Type      string          `json:"type"`
	Severity  domain.Severity `json:"severity"`
	StartedAt time.Time       `json:"started_at"`
	EndedAt   *time.Time      `json:"ended_at"`
	Duration  string          `json:"duration"`
	Labels    domain.Labels   `json:"labels"`
	Payload   map[string]any  `json:"payload,omitempty"`
}

func newEventsCmd(g *globalFlags) *cobra.Command {
	var (
		eventType string
		severity  string
		since     string
		until     string
		openOnly  bool
		limit     int
	)
	cmd := &cobra.Command{
		Use:   "events",
		Short: "List events from the store.",
		Long: `List the events that sentineld recorded, oldest first.

--since and --until take a relative duration back from now (30m, 24h, 7d, 2w),
an RFC 3339 timestamp (2026-12-19T10:00:00Z) or a date (2026-12-19, UTC). They
filter on the start time of the event; --until is exclusive.

--limit keeps the most recent N events of those that match (0 = all).

Exits with code 2 when no event matches.`,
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

			now := time.Now().UTC()
			sinceT, err := cmdutil.ParseSince(since, now)
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			untilT, err := cmdutil.ParseSince(until, now)
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			sev := domain.Severity(strings.ToLower(severity))
			if severity != "" && !sev.Valid() {
				return exitErr(exitGeneric, fmt.Errorf("invalid severity %q (want info, warning, error or critical)", severity))
			}
			if limit < 0 {
				return exitErr(exitGeneric, fmt.Errorf("--limit must be 0 or greater, got %d", limit))
			}

			// The store returns events oldest first and its Limit keeps the oldest
			// ones, so the limit is applied here to keep the most recent.
			evs, err := st.Reader().Events(cmd.Context(), store.EventFilter{
				Type:     eventType,
				Severity: sev,
				Since:    sinceT,
				Until:    untilT,
				OpenOnly: openOnly,
			})
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			if len(evs) == 0 {
				return errNoData("no events match the filter")
			}
			if limit > 0 && len(evs) > limit {
				evs = evs[len(evs)-limit:]
			}

			payload := make([]eventRow, 0, len(evs))
			rows := make([][]string, 0, len(evs))
			for _, ev := range evs {
				duration := cmdutil.FormatDuration(ev.Duration(now))
				var ended *time.Time
				endedText := "open"
				if ev.EndedAt != nil {
					t := ev.EndedAt.UTC()
					ended, endedText = &t, t.Format(time.RFC3339)
				}
				started := ev.StartedAt.UTC()
				payload = append(payload, eventRow{
					ID:        ev.ID,
					Type:      ev.Type,
					Severity:  ev.Severity,
					StartedAt: started,
					EndedAt:   ended,
					Duration:  duration,
					Labels:    ev.Labels,
					Payload:   ev.Payload,
				})
				rows = append(rows, []string{
					fmt.Sprint(ev.ID), ev.Type, ev.Severity.String(), started.Format(time.RFC3339), endedText, duration,
				})
			}

			header := []string{"ID", "TYPE", "SEVERITY", "STARTED", "ENDED", "DURATION"}
			return render(cmd, format, header, rows, payload)
		},
	}
	cmd.Flags().StringVar(&eventType, "type", "", "only events of this type (e.g. internet_down)")
	cmd.Flags().StringVar(&severity, "severity", "", "only events of this severity: info, warning, error or critical")
	cmd.Flags().StringVar(&since, "since", "", "only events that started at or after this time (30m, 24h, 7d, RFC 3339 or YYYY-MM-DD)")
	cmd.Flags().StringVar(&until, "until", "", "only events that started before this time (same formats as --since)")
	cmd.Flags().BoolVar(&openOnly, "open", false, "only events that have not ended")
	cmd.Flags().IntVar(&limit, "limit", defaultEventsLimit, "show at most this many events, the most recent (0 = all)")
	return cmd
}
