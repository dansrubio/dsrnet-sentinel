// modules/dashboard/dashboard.go
// The read-only dashboard read model: summary, interfaces, ping, devices, usage and events.
// Used by the native GUI; depends on modules/domain, modules/store, modules/usage and modules/cmdutil.
package dashboard

import (
	"context"
	"errors"
	"fmt"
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
	Interfaces   []IfaceRow
	Ping         []PingRow
	Devices      []DeviceRow
	Usage        UsageSummary
	EventsOpen   int64
	Events24h    int64
	Events       []EventRow
}

// Loader loads Snapshots from a read-only store reader.
type Loader struct {
	reader    *store.Reader
	storePath string
	clock     func() time.Time
	ifaces    InterfaceLister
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
	if snap.Usage, err = loadUsage(ctx, r, now); err != nil {
		return Snapshot{}, err
	}
	if snap.Events, snap.EventsOpen, snap.Events24h, err = loadEvents(ctx, r, now); err != nil {
		return Snapshot{}, err
	}

	geoMS, err := r.LatestMetrics(ctx, store.MetricFilter{Source: "geo", Metric: "geo_info", Desc: true, Limit: 1})
	if err != nil {
		return Snapshot{}, fmt.Errorf("dashboard: geo metric: %w", err)
	}
	if len(geoMS) > 0 {
		snap.Geo = joinGeoLine(geoMS[0].Labels)
	}
	return snap, nil
}
