// modules/daemon/daemon.go
// Daemon: runs the samplers on timers, writes their metrics, feeds the alert sink and prunes old data.
// Used by modules/cmd/sentineld; depends on modules/config, modules/domain, modules/platform, modules/store,
// modules/netdev, modules/probe, modules/devices and modules/geo. It does not import modules/alerts.

// Package daemon orchestrates sentineld: it owns the sampling loops and is the
// single writer of metrics to the store.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/config"
	"github.com/dansrubio/dsrnet-sentinel/modules/devices"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/geo"
	"github.com/dansrubio/dsrnet-sentinel/modules/netdev"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
	"github.com/dansrubio/dsrnet-sentinel/modules/probe"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// ErrClosed is returned by Run and RunOnce after Close.
var ErrClosed = errors.New("daemon: closed")

// alertCloseTimeout is how long Close waits for the alert sink to close.
const alertCloseTimeout = 5 * time.Second

// Options configures a Daemon.
//
// The caller owns the store: it opens Store before New and closes it after
// Daemon.Close. The daemon never closes the store. This lets the caller build
// the alert engine on the same store (its Writer) before the daemon exists.
type Options struct {
	Config      config.Config
	Logger      *slog.Logger
	Clock       func() time.Time              // default time.Now; also the clock of all samplers
	Store       *store.Store                  // required; opened by the caller, who also closes it
	NetCounters platform.NetCounters          // required if Config.Netdev.Enabled
	ICMP        platform.ICMPSender           // required if the probe targets include ping
	DNS         platform.DNSResolver          // required if the probe targets include dns
	HTTP        platform.HTTPProber           // required if the probe targets include http
	ARPScanner  platform.ARPScanner           // required if Config.Lan.Enabled
	DeviceInfo  platform.DeviceInfoDiscoverer // optional; LAN model metadata
	GeoProvider geo.Provider                  // required if Config.Privacy.Geo or Config.Privacy.PublicIP
	AlertSink   AlertSink                     // optional; nil = no alerts
}

// Daemon runs the sampling loops. Create it with New.
type Daemon struct {
	opts   Options
	store  *store.Store
	writer *store.Writer
	netdev *netdev.Sampler
	probe  *probe.Sampler
	lan    *devices.Sampler
	geoSvc *geo.Service
	alert  AlertSink
	clock  func() time.Time
	log    *slog.Logger

	mu     sync.Mutex
	closed bool
}

// New checks the options and builds the samplers. It starts no goroutines.
func New(opts Options) (*Daemon, error) {
	if opts.Logger == nil {
		return nil, errors.New("daemon: logger is required")
	}
	if opts.Store == nil {
		return nil, errors.New("daemon: store is required")
	}
	if err := opts.Config.Validate(); err != nil {
		return nil, fmt.Errorf("daemon: %w", err)
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.Config.Netdev.Enabled && opts.NetCounters == nil {
		return nil, errors.New("daemon: netdev is enabled but platform.NetCounters is nil")
	}
	targets, err := probeTargets(opts)
	if err != nil {
		return nil, err
	}
	if opts.Config.Lan.Enabled && opts.ARPScanner == nil {
		return nil, errors.New("daemon: lan enabled but ARPScanner is nil")
	}
	if geoEnabled(opts.Config.Privacy) && opts.GeoProvider == nil {
		return nil, errors.New("daemon: geo enabled but GeoProvider is nil")
	}

	writer, err := opts.Store.Writer()
	if err != nil {
		return nil, fmt.Errorf("daemon: store writer: %w", err)
	}
	d := &Daemon{
		opts:   opts,
		store:  opts.Store,
		writer: writer,
		alert:  opts.AlertSink,
		clock:  opts.Clock,
		log:    opts.Logger,
	}
	if opts.Config.Netdev.Enabled {
		d.netdev = netdev.NewSampler(opts.NetCounters,
			netdev.WithExclude(opts.Config.Netdev.Exclude...),
			netdev.WithExcludePrefixes(opts.Config.Netdev.ExcludePrefixes...),
			netdev.WithClock(opts.Clock),
		)
	}
	if len(targets) > 0 {
		d.probe, err = probe.NewSampler(opts.ICMP, opts.DNS, opts.HTTP, targets,
			probe.WithClock(opts.Clock),
			probe.WithMaxConcurrency(opts.Config.Probe.MaxConcurrency),
		)
		if err != nil {
			return nil, fmt.Errorf("daemon: probe sampler: %w", err)
		}
	}
	if opts.Config.Lan.Enabled {
		d.lan = devices.NewSampler(opts.ARPScanner,
			devices.WithIface(opts.Config.Lan.Interface),
			devices.WithResolveHostnames(opts.Config.Privacy.ResolveHostnames),
			devices.WithResolveVendors(opts.Config.Privacy.ResolveVendors),
			devices.WithDeviceInfo(opts.DeviceInfo),
			devices.WithClock(opts.Clock),
		)
	}
	if geoEnabled(opts.Config.Privacy) {
		d.geoSvc = geo.NewService(opts.GeoProvider,
			geo.WithReader(opts.Store.Reader()),
			geo.WithWriter(writer),
			geo.WithAllowGeo(opts.Config.Privacy.Geo),
			geo.WithCacheTTL(opts.Config.Geo.CacheTTL.Std()),
			geo.WithClock(opts.Clock),
		)
	}
	return d, nil
}

// geoEnabled reports whether any geo data may be looked up under the
// configured privacy policy.
func geoEnabled(p config.PrivacyConfig) bool {
	return p.Geo || p.PublicIP
}

// probeTargets converts the configured targets and checks that the platform
// provides what each kind needs. It returns nil when probing is disabled.
func probeTargets(opts Options) ([]probe.Target, error) {
	if !opts.Config.Probe.Enabled {
		return nil, nil
	}
	targets := make([]probe.Target, 0, len(opts.Config.Probe.Targets))
	for i, t := range opts.Config.Probe.Targets {
		var missing string
		switch t.Kind {
		case config.KindPing:
			if opts.ICMP == nil {
				missing = "platform.ICMPSender"
			}
		case config.KindDNS:
			if opts.DNS == nil {
				missing = "platform.DNSResolver"
			}
		case config.KindHTTP:
			if opts.HTTP == nil {
				missing = "platform.HTTPProber"
			}
		}
		if missing != "" {
			return nil, fmt.Errorf("daemon: probe target %d (%s): %s is nil", i, t.Kind, missing)
		}
		targets = append(targets, probe.Target{Kind: t.Kind, Address: t.Address, Resolver: t.Resolver, Count: t.Count})
	}
	return targets, nil
}

// loop is one periodic job of Run.
type loop struct {
	name  string
	every time.Duration
	fn    func(context.Context) error
}

// Run starts the sampling, probing and retention loops and blocks until ctx is
// done. Each loop runs its job once at once and then on every tick.
//
// An error in one cycle is logged by the job and the loop tries again on the
// next tick, so no cycle error ends Run. Run waits for every loop to stop and
// returns nil when ctx was cancelled, which is the only way it ends. It returns
// ErrClosed if the daemon was closed. Run is meant to be called once.
func (d *Daemon) Run(ctx context.Context) error {
	if d.isClosed() {
		return ErrClosed
	}
	cfg := d.opts.Config.Daemon
	var loops []loop
	if d.netdev != nil {
		loops = append(loops, loop{"sample", cfg.SampleInterval.Std(), d.sampleOnce})
	}
	if d.probe != nil {
		loops = append(loops, loop{"probe", cfg.ProbeInterval.Std(), d.probeOnce})
	}
	if d.lan != nil {
		loops = append(loops, loop{"lan", d.opts.Config.Lan.ScanInterval.Std(), d.lanOnce})
	}
	if d.geoSvc != nil {
		loops = append(loops, loop{"geo", d.opts.Config.Geo.RefreshInterval.Std(), d.geoOnce})
	}
	loops = append(loops, loop{"retention", cfg.RetentionInterval.Std(), d.retentionOnce})

	var wg sync.WaitGroup
	for _, l := range loops {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.runLoop(ctx, l)
		}()
	}
	wg.Wait()
	return nil
}

func (d *Daemon) runLoop(ctx context.Context, l loop) {
	tick := func() {
		if ctx.Err() != nil {
			return
		}
		_ = l.fn(ctx) // the job has already logged the error
	}
	tick()
	t := time.NewTicker(l.every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			tick()
		}
	}
}

// RunOnce runs one sampling, one probing, one LAN scan, one geo lookup and
// one retention cycle, in that order, and returns the first error.
func (d *Daemon) RunOnce(ctx context.Context) error {
	if d.isClosed() {
		return ErrClosed
	}
	for _, job := range []func(context.Context) error{d.sampleOnce, d.probeOnce, d.lanOnce, d.geoOnce, d.retentionOnce} {
		if err := job(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (d *Daemon) sampleOnce(ctx context.Context) error {
	if d.netdev == nil {
		return nil
	}
	ms, err := d.netdev.Sample(ctx)
	if err != nil {
		return d.fail(ctx, "traffic sampling failed", err)
	}
	return d.record(ctx, "netdev", ms)
}

func (d *Daemon) probeOnce(ctx context.Context) error {
	if d.probe == nil {
		return nil
	}
	ms, err := d.probe.Sample(ctx)
	if err != nil {
		return d.fail(ctx, "probing failed", err)
	}
	return d.record(ctx, "probe", ms)
}

// lanOnce runs one LAN scan: it writes the device metrics and the
// appeared/disappeared events to the store (discarding the IDs WriteEvent
// assigns) and then feeds the alert sink, dispatching the events through
// OnEvents when the sink implements EventAwareAlertSink. Sink errors are
// logged and do not fail the cycle, mirroring record.
func (d *Daemon) lanOnce(ctx context.Context) error {
	if d.lan == nil {
		return nil
	}
	ms, evs, err := d.lan.Sample(ctx)
	if err != nil {
		return d.fail(ctx, "lan sampling failed", err)
	}
	if len(ms) > 0 {
		if _, err := d.writer.WriteMetrics(ctx, ms); err != nil {
			return d.fail(ctx, "writing metrics failed", err)
		}
	}
	for _, ev := range evs {
		if _, err := d.writer.WriteEvent(ctx, ev); err != nil {
			return d.fail(ctx, "writing event failed", err)
		}
	}
	if d.alert != nil {
		if err := d.alert.OnMetrics(ctx, ms); err != nil {
			d.log.Warn("alert evaluation failed", "source", "lan", "error", err)
		}
		if ea, ok := d.alert.(EventAwareAlertSink); ok && len(evs) > 0 {
			if err := ea.OnEvents(ctx, evs); err != nil {
				d.log.Warn("alert engine OnEvents failed", "error", err)
			}
		}
	}
	d.log.Debug("lan scan done", "metrics", len(ms), "events", len(evs))
	return nil
}

// geoOnce runs one geo lookup of the machine's public IP: it writes the geo
// metrics, hands them to the alert sink, and, when the public IP changed
// since the previous geo_info sample, writes a public_ip_changed event and
// closes it in the same tick. Provider errors are non-fatal: they are logged
// and the cycle ends successfully.
func (d *Daemon) geoOnce(ctx context.Context) error {
	if d.geoSvc == nil {
		return nil
	}
	now := d.clock().UTC()
	prev := d.latestGeoIP(ctx)
	info, cached, err := d.geoSvc.Lookup(ctx, "")
	if err != nil {
		msg := "geo lookup failed"
		if errors.Is(err, geo.ErrRateLimited) {
			msg = "geo rate limited"
		}
		_ = d.fail(ctx, msg, err) // logged only; the cycle still succeeds
		return nil
	}
	labels := domain.Labels{
		"ip":           info.IP,
		"country":      info.Country,
		"country_code": info.CountryCode,
		"city":         info.City,
		"region":       info.Region,
		"asn":          info.ASN,
		"org":          info.Org,
	}
	ms := []domain.Metric{
		{Timestamp: now, Source: "geo", Metric: "geo_info", Labels: labels, Value: 1},
	}
	if d.opts.Config.Privacy.Geo && (info.Latitude != 0 || info.Longitude != 0) {
		ll := domain.Labels{"ip": info.IP}
		ms = append(ms,
			domain.Metric{Timestamp: now, Source: "geo", Metric: "geo_latitude", Labels: ll, Value: info.Latitude},
			domain.Metric{Timestamp: now, Source: "geo", Metric: "geo_longitude", Labels: ll, Value: info.Longitude},
		)
	}
	if _, err := d.writer.WriteMetrics(ctx, ms); err != nil {
		return d.fail(ctx, "writing geo metrics failed", err)
	}
	if d.alert != nil {
		if err := d.alert.OnMetrics(ctx, ms); err != nil {
			d.log.Warn("alert evaluation failed", "source", "geo", "error", err)
		}
	}
	if prev != "" && prev != info.IP {
		ev, err := domain.NewEvent("public_ip_changed", domain.SeverityInfo, now,
			domain.Labels{"old_ip": prev, "new_ip": info.IP},
			map[string]any{"old_ip": prev, "new_ip": info.IP})
		if err != nil {
			return d.fail(ctx, "building public_ip_changed event failed", err)
		}
		id, err := d.writer.WriteEvent(ctx, ev)
		if err != nil {
			return d.fail(ctx, "writing event failed", err)
		}
		if err := d.writer.CloseEvent(ctx, id, now); err != nil {
			d.log.Warn("closing public_ip_changed event failed", "error", err)
		}
	}
	d.log.Debug("geo lookup done", "cached", cached, "ip", info.IP, "country", info.Country)
	return nil
}

// latestGeoIP returns the ip label of the newest geo_info sample, or "" when
// there is none (or it cannot be read).
func (d *Daemon) latestGeoIP(ctx context.Context) string {
	ms, err := d.store.Reader().LatestMetrics(ctx, store.MetricFilter{
		Source: "geo", Metric: "geo_info", Desc: true, Limit: 1,
	})
	if err != nil || len(ms) == 0 {
		return ""
	}
	return ms[0].Labels.Get("ip")
}

// record writes ms to the store and then hands them to the alert sink. A sink
// error is logged and does not fail the cycle.
func (d *Daemon) record(ctx context.Context, kind string, ms []domain.Metric) error {
	if len(ms) == 0 {
		return nil
	}
	if _, err := d.writer.WriteMetrics(ctx, ms); err != nil {
		return d.fail(ctx, "writing metrics failed", err)
	}
	if d.alert != nil {
		if err := d.alert.OnMetrics(ctx, ms); err != nil {
			d.log.Warn("alert evaluation failed", "source", kind, "error", err)
		}
	}
	d.log.Debug("metrics written", "source", kind, "count", len(ms))
	return nil
}

func (d *Daemon) retentionOnce(ctx context.Context) error {
	r := d.opts.Config.Retention
	stats, err := d.store.Prune(ctx, store.RetentionPolicy{
		MetricsMaxAge: r.MetricsMaxAge.Std(),
		EventsMaxAge:  r.EventsMaxAge.Std(),
		BatchSize:     r.BatchSize,
	})
	if err != nil {
		return d.fail(ctx, "retention failed", err)
	}
	d.log.Info("retention done", "metrics_deleted", stats.MetricsDeleted, "events_deleted", stats.EventsDeleted)
	if d.geoSvc != nil {
		n, err := d.writer.GeoCacheDeleteExpired(ctx, d.clock().UTC())
		if err != nil {
			d.log.Warn("geo cache prune failed", "error", err)
		} else if n > 0 {
			d.log.Debug("geo cache pruned", "deleted", n)
		}
	}
	return nil
}

// fail logs err at warn, unless it only reflects that ctx ended, and returns it.
func (d *Daemon) fail(ctx context.Context, msg string, err error) error {
	if ctx.Err() == nil {
		d.log.Warn(msg, "error", err)
	}
	return err
}

func (d *Daemon) isClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}

// Close releases what the daemon holds. It first closes the alert sink, if it
// has a Close(context.Context) error method, with a 5 second limit, so that it
// can end its open events while the store is still open. It does NOT close the
// store: the caller that opened it closes it afterwards.
//
// Close is idempotent. Call it after Run has returned. An error from the sink
// is logged at warn and also returned.
func (d *Daemon) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	d.closed = true

	closer, ok := d.alert.(interface{ Close(context.Context) error })
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), alertCloseTimeout)
	defer cancel()
	if err := closer.Close(ctx); err != nil {
		d.log.Warn("closing the alert sink failed", "error", err)
		return fmt.Errorf("daemon: close alert sink: %w", err)
	}
	return nil
}
