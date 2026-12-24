// modules/hotspot/repo.go
// Persistence interfaces and time-range helpers used by the hotspot services.
// Used by every hotspot manager; depends only on types.go and the standard library.
package hotspot

import (
	"context"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// Repository is the persistence contract implemented by modules/store.
type Repository interface {
	LoadConfig(ctx context.Context) (Config, bool, error)
	SaveConfig(ctx context.Context, cfg Config) error

	ListLabels(ctx context.Context) (map[string]string, error)
	SetLabel(ctx context.Context, mac, label string) error

	ListWhitelist(ctx context.Context) ([]WhitelistEntry, error)
	PutWhitelist(ctx context.Context, entry WhitelistEntry) error
	DeleteWhitelist(ctx context.Context, mac string) error

	ListBlacklist(ctx context.Context, includeInactive bool) ([]BlacklistEntry, error)
	PutBlacklist(ctx context.Context, entry BlacklistEntry) error
	DeleteBlacklist(ctx context.Context, mac string) error

	ListReservations(ctx context.Context) ([]Reservation, error)
	PutReservation(ctx context.Context, res Reservation) error
	DeleteReservation(ctx context.Context, mac string) error

	AddTrafficSample(ctx context.Context, s TrafficSample) error
	QueryTrafficSamples(ctx context.Context, r TimeRange, limit int) ([]TrafficSample, error)
	AddDeviceTraffic(ctx context.Context, samples []DeviceTrafficSample) error
	QueryDeviceConsumption(ctx context.Context, r TimeRange) ([]DeviceConsumption, error)
	ListDeviceUsage(ctx context.Context) (map[string]DeviceUsage, error)
	UpsertDeviceUsage(ctx context.Context, u DeviceUsage) error

	AddEvent(ctx context.Context, e Event) (int64, error)
	QueryEvents(ctx context.Context, f EventFilter) ([]Event, error)
	MaxConnectedSince(ctx context.Context, from time.Time) (int, error)
	PruneHotspot(ctx context.Context, before time.Time) error
}

// OS is the privileged operating-system contract, implemented in modules/platform.
// Implementations must validate every argument and never build shell commands from user input.
type OS interface {
	DetectCapabilities(ctx context.Context, config Config) (Capabilities, error)
	Status(ctx context.Context, cfg Config) (RuntimeStatus, error)
	Start(ctx context.Context, cfg Config) error
	Stop(ctx context.Context, cfg Config) error
	Kick(ctx context.Context, adapter, mac string) error
	DisconnectAll(ctx context.Context, adapter string) error
	Stations(ctx context.Context, adapter string, cfg Config) ([]Station, error)
	DeviceHints(ctx context.Context, adapter string, cfg Config) ([]Station, error)
	ApplyBandwidth(ctx context.Context, adapter string, cfg BandwidthConfig) error
	ClearBandwidth(ctx context.Context, adapter string) error
	ApplyDHCP(ctx context.Context, cfg Config, reservations []Reservation) error
	ApplyAccessPolicy(ctx context.Context, cfg Config, allow, deny []string, whitelistOn bool) error
	ApplyInternetAccess(ctx context.Context, adapter string, allowInternet, localOnly bool) error
	Vendor(ctx context.Context, mac string) string
}

// Pinger performs ICMP echo tests; platform.Provider.ICMP satisfies it.
type Pinger interface {
	Ping(ctx context.Context, host string, count int) (domain.PingStats, error)
}

// CounterReader reads interface byte counters; platform.Provider.NetCounters satisfies it.
type CounterReader interface {
	Read(ctx context.Context) (map[string]domain.Counters, error)
}

// NowFunc returns the current time; injectable for deterministic tests.
type NowFunc func() time.Time

// rangeWithLimit normalises a time range to valid bounds.
func rangeWithLimit(r TimeRange, now time.Time, defaultSpan time.Duration) TimeRange {
	if r.To.IsZero() {
		r.To = now
	}
	if r.From.IsZero() {
		r.From = r.To.Add(-defaultSpan)
	}
	if r.From.After(r.To) {
		r.From, r.To = r.To, r.From
	}
	return r
}
