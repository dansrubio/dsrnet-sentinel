// modules/daemon/daemon.go
// Daemon: runs the samplers on timers, writes their metrics, feeds the alert sink and prunes old data.
// Used by modules/cmd/sentineld; depends on modules/config, modules/domain, modules/platform, modules/store,
// modules/netdev and modules/probe. It does not import modules/alerts.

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
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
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
	Clock       func() time.Time     // default time.Now; also the clock of both samplers
	Store       *store.Store         // required; opened by the caller, who also closes it
	NetCounters platform.NetCounters // required if Config.Netdev.Enabled
	ICMP        platform.ICMPSender  // required if the probe targets include ping
	DNS         platform.DNSResolver // required if the probe targets include dns
	HTTP        platform.HTTPProber  // required if the probe targets include http
	AlertSink   AlertSink            // optional; nil = no alerts
}

// Daemon runs the sampling loops. Create it with New.
type Daemon struct {
	opts   Options
	store  *store.Store
	writer *store.Writer
	netdev *netdev.Sampler
	probe  *probe.Sampler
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
	return d, nil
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

// RunOnce runs one sampling, one probing and one retention cycle, in that
// order, and returns the first error.
func (d *Daemon) RunOnce(ctx context.Context) error {
	if d.isClosed() {
		return ErrClosed
	}
	for _, job := range []func(context.Context) error{d.sampleOnce, d.probeOnce, d.retentionOnce} {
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
