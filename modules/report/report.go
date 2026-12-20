// modules/report/report.go
// Report document model and the Builder that fills it from the store: status, probes, events and usage.
// Used by the sentinel CLI and the Markdown and JSON exporters; depends on modules/domain, modules/store, modules/usage and the standard library only.

// Package report assembles a document that describes the state of the store
// and renders it as Markdown or JSON.
//
// The Builder only reads from the store. It does no formatting: the exporters
// (WriteMarkdown, WriteJSON) turn a Report into text.
package report

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

const (
	// DefaultWindow is the period of the events section when none is given.
	DefaultWindow = 24 * time.Hour
	// DefaultStaleAfter is how old the newest metric may be before the daemon counts as stale.
	DefaultStaleAfter = 30 * time.Second

	// latestLimit bounds how many samples are read to find the newest of each interface or target.
	latestLimit = 200
)

// SummarySection describes the report itself and the freshness of the data.
type SummarySection struct {
	GeneratedAt      time.Time     `json:"generated_at"`
	Window           string        `json:"window"` // time.Duration.String(), e.g. "24h0m0s"
	StorePath        string        `json:"store_path"`
	SchemaVersion    int           `json:"schema_version"`
	LastMetricAt     time.Time     `json:"last_metric_at"` // zero when the store has no metrics
	DaemonStale      bool          `json:"daemon_stale"`
	DaemonStaleAfter time.Duration `json:"daemon_stale_after"` // nanoseconds
}

// InterfaceRow is the latest traffic rate of one interface, in bytes per second.
type InterfaceRow struct {
	Iface  string    `json:"iface"`
	RxRate float64   `json:"rx_rate"`
	TxRate float64   `json:"tx_rate"`
	At     time.Time `json:"at"`
}

// ProbeRow is the latest result of one ping target.
type ProbeRow struct {
	Target string    `json:"target"`
	OK     float64   `json:"ok"`     // 1 reachable, 0 not
	RTTMs  float64   `json:"rtt_ms"` // 0 when unknown
	At     time.Time `json:"at"`
}

// EventRow is one event of the window. It has no formatted duration: exporters
// compute it from StartedAt and EndedAt.
type EventRow struct {
	ID        int64           `json:"id"`
	Type      string          `json:"type"`
	Severity  domain.Severity `json:"severity"`
	StartedAt time.Time       `json:"started_at"`
	EndedAt   *time.Time      `json:"ended_at"`
	Labels    domain.Labels   `json:"labels"`
	Payload   map[string]any  `json:"payload,omitempty"`
}

// Report is the whole document. All times are UTC.
type Report struct {
	Summary    SummarySection   `json:"summary"`
	Interfaces []InterfaceRow   `json:"interfaces"`
	Probes     []ProbeRow       `json:"probes"`
	Events     []EventRow       `json:"events"`      // started within the window, oldest first
	OpenEvents int              `json:"open_events"` // open now, whenever they started
	UsageDay   usage.Result     `json:"usage_day"`
	UsageMonth usage.Result     `json:"usage_month"`
	Projection usage.Projection `json:"projection"`
}

// Builder builds a Report from a store. Build keeps no state, so one Builder
// can be used from several goroutines.
type Builder struct {
	Reader        *store.Reader
	Path          string                             // store path, for display
	Clock         func() time.Time                   // default time.Now
	Window        time.Duration                      // events section; default 24h
	StaleAfter    time.Duration                      // default 30s
	SchemaVersion func(context.Context) (int, error) // nil reports version 0
}

// Option changes a Builder.
type Option func(*Builder)

// WithClock sets the clock that gives the generation time.
func WithClock(now func() time.Time) Option {
	return func(b *Builder) {
		if now != nil {
			b.Clock = now
		}
	}
}

// WithWindow sets how far back the events section looks. Build rejects a
// window that is not positive.
func WithWindow(d time.Duration) Option { return func(b *Builder) { b.Window = d } }

// WithStaleAfter sets how old the newest metric may be before the daemon is
// reported as stale.
func WithStaleAfter(d time.Duration) Option { return func(b *Builder) { b.StaleAfter = d } }

// WithSchemaVersionFunc sets the function that reads the schema version of the
// store, usually (*store.Store).SchemaVersion.
func WithSchemaVersionFunc(f func(context.Context) (int, error)) Option {
	return func(b *Builder) { b.SchemaVersion = f }
}

// NewBuilder returns a Builder for reader. path is only shown in the report.
func NewBuilder(reader *store.Reader, path string, opts ...Option) *Builder {
	b := &Builder{
		Reader:     reader,
		Path:       path,
		Clock:      time.Now,
		Window:     DefaultWindow,
		StaleAfter: DefaultStaleAfter,
	}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// Build reads the store and returns the report. An empty store gives a report
// with empty sections, not an error; any read error is returned.
func (b *Builder) Build(ctx context.Context) (Report, error) {
	if b.Reader == nil {
		return Report{}, errors.New("report: no store reader")
	}
	if b.Window <= 0 {
		return Report{}, fmt.Errorf("report: window must be greater than zero, got %s", b.Window)
	}
	clock := b.Clock
	if clock == nil {
		clock = time.Now
	}
	now := clock().UTC()

	rep := Report{
		Summary: SummarySection{
			GeneratedAt:      now,
			Window:           b.Window.String(),
			StorePath:        b.Path,
			DaemonStaleAfter: b.StaleAfter,
		},
		Interfaces: []InterfaceRow{},
		Probes:     []ProbeRow{},
		Events:     []EventRow{},
	}

	if b.SchemaVersion != nil {
		v, err := b.SchemaVersion(ctx)
		if err != nil {
			return Report{}, fmt.Errorf("report: schema version: %w", err)
		}
		rep.Summary.SchemaVersion = v
	}

	if err := b.summary(ctx, &rep, now); err != nil {
		return Report{}, err
	}
	if err := b.interfaces(ctx, &rep); err != nil {
		return Report{}, err
	}
	if err := b.probes(ctx, &rep); err != nil {
		return Report{}, err
	}
	if err := b.events(ctx, &rep, now); err != nil {
		return Report{}, err
	}

	var err error
	if rep.UsageDay, err = usage.Query(ctx, b.Reader, usage.PeriodDay, "", now); err != nil {
		return Report{}, fmt.Errorf("report: usage (day): %w", err)
	}
	if rep.UsageMonth, err = usage.Query(ctx, b.Reader, usage.PeriodMonth, "", now); err != nil {
		return Report{}, fmt.Errorf("report: usage (month): %w", err)
	}
	if rep.Projection, err = usage.ProjectMonth(ctx, b.Reader, "", now); err != nil {
		return Report{}, fmt.Errorf("report: projection: %w", err)
	}
	return rep, nil
}

// summary fills the freshness fields: when the last metric arrived and whether
// that is too long ago.
func (b *Builder) summary(ctx context.Context, rep *Report, now time.Time) error {
	latest, err := b.Reader.LatestMetrics(ctx, store.MetricFilter{Desc: true, Limit: 1})
	if err != nil {
		return fmt.Errorf("report: latest metric: %w", err)
	}
	if len(latest) == 0 {
		rep.Summary.DaemonStale = true // no metrics yet
		return nil
	}
	rep.Summary.LastMetricAt = latest[0].Timestamp.UTC()
	rep.Summary.DaemonStale = now.Sub(rep.Summary.LastMetricAt) > b.StaleAfter
	return nil
}

// interfaces fills the latest rx and tx rate of every interface.
func (b *Builder) interfaces(ctx context.Context, rep *Report) error {
	rx, err := b.newest(ctx, "iface", "rx_rate", "iface")
	if err != nil {
		return err
	}
	tx, err := b.newest(ctx, "iface", "tx_rate", "iface")
	if err != nil {
		return err
	}
	names := make(map[string]struct{}, len(rx)+len(tx))
	for n := range rx {
		names[n] = struct{}{}
	}
	for n := range tx {
		names[n] = struct{}{}
	}
	for n := range names {
		row := InterfaceRow{Iface: n, RxRate: rx[n].Value, TxRate: tx[n].Value, At: rx[n].Timestamp}
		if t := tx[n].Timestamp; t.After(row.At) {
			row.At = t
		}
		row.At = row.At.UTC()
		rep.Interfaces = append(rep.Interfaces, row)
	}
	sort.Slice(rep.Interfaces, func(i, j int) bool { return rep.Interfaces[i].Iface < rep.Interfaces[j].Iface })
	return nil
}

// probes fills the latest ok and rtt_ms of every ping target.
func (b *Builder) probes(ctx context.Context, rep *Report) error {
	ok, err := b.newest(ctx, "ping", "ok", "target")
	if err != nil {
		return err
	}
	rtt, err := b.newest(ctx, "ping", "rtt_ms", "target")
	if err != nil {
		return err
	}
	for target, m := range ok {
		rep.Probes = append(rep.Probes, ProbeRow{Target: target, OK: m.Value, RTTMs: rtt[target].Value, At: m.Timestamp.UTC()})
	}
	sort.Slice(rep.Probes, func(i, j int) bool { return rep.Probes[i].Target < rep.Probes[j].Target })
	return nil
}

// events fills the events that started within the window and counts the open ones.
func (b *Builder) events(ctx context.Context, rep *Report, now time.Time) error {
	evs, err := b.Reader.Events(ctx, store.EventFilter{Since: now.Add(-b.Window)})
	if err != nil {
		return fmt.Errorf("report: events: %w", err)
	}
	for _, ev := range evs {
		row := EventRow{
			ID:        ev.ID,
			Type:      ev.Type,
			Severity:  ev.Severity,
			StartedAt: ev.StartedAt.UTC(),
			Labels:    ev.Labels,
			Payload:   ev.Payload,
		}
		if ev.EndedAt != nil {
			t := ev.EndedAt.UTC()
			row.EndedAt = &t
		}
		rep.Events = append(rep.Events, row)
	}
	open, err := b.Reader.CountEvents(ctx, store.EventFilter{OpenOnly: true})
	if err != nil {
		return fmt.Errorf("report: open events: %w", err)
	}
	rep.OpenEvents = int(open)
	return nil
}

// newest returns, for each value of label, the newest sample of source/metric.
func (b *Builder) newest(ctx context.Context, source, metric, label string) (map[string]domain.Metric, error) {
	ms, err := b.Reader.LatestMetrics(ctx, store.MetricFilter{Source: source, Metric: metric, Desc: true, Limit: latestLimit})
	if err != nil {
		return nil, fmt.Errorf("report: read %s/%s: %w", source, metric, err)
	}
	out := make(map[string]domain.Metric)
	for _, m := range ms { // newest first, so the first one seen of each value is the newest
		key, ok := m.Labels[label]
		if !ok {
			continue
		}
		if _, seen := out[key]; !seen {
			out[key] = m
		}
	}
	return out, nil
}
