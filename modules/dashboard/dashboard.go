// modules/dashboard/dashboard.go
// The read-only dashboard read model: summary, interfaces, ping, devices, usage and events.
// Used by the native GUI; depends on modules/domain, modules/store, modules/usage and modules/cmdutil.
package dashboard

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

const (
	// staleAfter mirrors the TUI: data older than this counts as stale.
	staleAfter = 30 * time.Second
	// eventsWindow is how far back the event list and counts look.
	eventsWindow = 24 * time.Hour
	// scanLimit bounds how many of the newest metrics are read per series.
	scanLimit = 200
	// devicesScanLimit bounds the device_present metrics read back.
	devicesScanLimit = 5000
	// eventsLimit bounds the events returned in one load.
	eventsLimit = 200
	// historyScanLimit bounds the rate samples read back to build the charts.
	historyScanLimit = 1200
	// latencyScanLimit bounds the ping samples read back for the latency chart.
	latencyScanLimit = 600
	// trafficPointsLimit is the number of traffic samples drawn in the chart.
	trafficPointsLimit = 120
	// latencyPointsLimit is the number of latency samples drawn in the chart.
	latencyPointsLimit = 60
	// usageCacheTTL is how long a computed day/month usage summary is reused
	// across Load calls; the month query is the most expensive read.
	usageCacheTTL = 15 * time.Second
)

// IfaceRow is the newest rx/tx rate of one interface, in bytes per second.
// Info is its current configuration, nil when it is not available.
type IfaceRow struct {
	Iface  string
	RxRate float64
	TxRate float64
	At     time.Time
	Info   *domain.InterfaceInfo
}

// PingRow is the newest probe result of one target.
type PingRow struct {
	Target      string
	OK          bool
	RTTMS       float64
	JitterMS    float64
	LossPercent float64
	At          time.Time
}

// DeviceRow is one device present in the newest LAN scan.
type DeviceRow struct {
	MAC      string
	IP       string
	Iface    string
	Hostname string
	Vendor   string
	Model    string
	LastSeen time.Time
}

// UsageSummary holds the day and month totals plus the month projection.
type UsageSummary struct {
	DayRxBytes   uint64
	DayTxBytes   uint64
	MonthRxBytes uint64
	MonthTxBytes uint64
	ProjRxBytes  uint64
	ProjTxBytes  uint64
}

// TrafficPoint is the summed download and upload rate (bytes per second) of
// all interfaces at one timestamp, for the traffic chart.
type TrafficPoint struct {
	At     time.Time
	RxRate float64
	TxRate float64
}

// LatencyPoint is the average ping response time (milliseconds) at one
// timestamp, for the latency chart.
type LatencyPoint struct {
	At    time.Time
	RTTMS float64
}

// EventRow is one event, flattened for display.
type EventRow struct {
	ID        int64
	Type      string
	Severity  string
	StartedAt time.Time
	EndedAt   *time.Time
	Open      bool
	Duration  string
	Labels    string
}

// Snapshot is the whole dashboard read model. Slices are never nil, so a
// section with no data renders as empty instead of missing.
type Snapshot struct {
	GeneratedAt  time.Time
	StorePath    string
	Stale        bool
	LastMetricAt *time.Time
	Geo          string
	PublicIP     string
	Interfaces   []IfaceRow
	Ping         []PingRow
	Devices      []DeviceRow
	Usage        UsageSummary
	EventsOpen   int64
	Events24h    int64
	Events       []EventRow
	Traffic      []TrafficPoint
	Latency      []LatencyPoint
}

// Loader loads Snapshots from a read-only store reader. It is safe for
// concurrent Load calls unless the optional live interface lister is not.
type Loader struct {
	reader    *store.Reader
	storePath string
	clock     func() time.Time
	ifaces    InterfaceLister

	// Usage is cached for usageCacheTTL because the month scans are costly
	// on large stores. The lock only guards the cache, never a DB query.
	usageMu    sync.Mutex
	usageGen   uint64
	usageValid bool
	usageAt    time.Time
	usage      UsageSummary
}

// InterfaceLister reads the current configuration of the host interfaces.
type InterfaceLister func(ctx context.Context) ([]domain.InterfaceInfo, error)

// LoaderOptions configures a Loader. Reader is required and must be read-only.
type LoaderOptions struct {
	Reader    *store.Reader
	StorePath string
	Clock     func() time.Time // default time.Now
	// Interfaces adds the live interface configuration to the rows; optional.
	Interfaces InterfaceLister
}

// NewLoader builds a Loader from opts.
func NewLoader(opts LoaderOptions) (*Loader, error) {
	if opts.Reader == nil {
		return nil, errors.New("dashboard: Reader is required")
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	return &Loader{reader: opts.Reader, storePath: opts.StorePath, clock: clock,
		ifaces: opts.Interfaces}, nil
}

// Load reads every section from the reader. The first failure aborts the
// whole snapshot: a half-empty view would look like missing data.
func (l *Loader) Load(ctx context.Context) (Snapshot, error) {
	now := l.clock().UTC()
	snap := Snapshot{
		GeneratedAt: now,
		StorePath:   l.storePath,
		Interfaces:  make([]IfaceRow, 0),
		Ping:        make([]PingRow, 0),
		Devices:     make([]DeviceRow, 0),
		Events:      make([]EventRow, 0),
		Traffic:     make([]TrafficPoint, 0),
		Latency:     make([]LatencyPoint, 0),
	}
	r := l.reader

	latest, err := r.LatestMetrics(ctx, store.MetricFilter{Desc: true, Limit: 1})
	if err != nil {
		return Snapshot{}, fmt.Errorf("dashboard: latest metric: %w", err)
	}
	if len(latest) == 0 {
		snap.Stale = true
	} else {
		t := latest[0].Timestamp.UTC()
		snap.LastMetricAt = &t
		snap.Stale = now.Sub(t) > staleAfter
	}

	if snap.Interfaces, err = loadInterfaces(ctx, r); err != nil {
		return Snapshot{}, err
	}
	l.addInterfaceInfo(ctx, snap.Interfaces)
	if snap.Ping, err = loadPing(ctx, r); err != nil {
		return Snapshot{}, err
	}
	if snap.Devices, err = loadDevices(ctx, r); err != nil {
		return Snapshot{}, err
	}
	if snap.Usage, err = l.cachedUsage(ctx, r, now); err != nil {
		return Snapshot{}, err
	}
	if snap.Events, snap.EventsOpen, snap.Events24h, err = loadEvents(ctx, r, now); err != nil {
		return Snapshot{}, err
	}
	if snap.Traffic, err = loadTrafficHistory(ctx, r); err != nil {
		return Snapshot{}, err
	}
	if snap.Latency, err = loadLatencyHistory(ctx, r); err != nil {
		return Snapshot{}, err
	}

	geoMS, err := r.LatestMetrics(ctx, store.MetricFilter{Source: "geo", Metric: "geo_info", Desc: true, Limit: 1})
	if err != nil {
		return Snapshot{}, fmt.Errorf("dashboard: geo metric: %w", err)
	}
	if len(geoMS) > 0 {
		snap.Geo = joinGeoLine(geoMS[0].Labels)
		snap.PublicIP = geoMS[0].Labels.Get("ip")
	}
	return snap, nil
}

// InvalidateUsage discards the cached usage totals so the next Load
// recomputes them (for example after a manual refresh).
func (l *Loader) InvalidateUsage() {
	l.usageMu.Lock()
	l.usageGen++
	l.usageValid = false
	l.usageMu.Unlock()
}

// cachedUsage returns the cached day/month usage summary while it is fresh
// relative to now, or computes and stores a new one. Results computed across
// an invalidation are returned but not cached.
func (l *Loader) cachedUsage(ctx context.Context, r *store.Reader, now time.Time) (UsageSummary, error) {
	l.usageMu.Lock()
	if l.usageValid && !now.Before(l.usageAt) && now.Sub(l.usageAt) < usageCacheTTL {
		summary := l.usage
		l.usageMu.Unlock()
		return summary, nil
	}
	gen := l.usageGen
	l.usageMu.Unlock()

	summary, err := loadUsage(ctx, r, now)
	if err != nil {
		return UsageSummary{}, err
	}
	l.usageMu.Lock()
	if l.usageGen == gen {
		l.usage = summary
		l.usageAt = now
		l.usageValid = true
	}
	l.usageMu.Unlock()
	return summary, nil
}
