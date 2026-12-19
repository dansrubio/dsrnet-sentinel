// modules/daemon/daemon_test.go
// Tests for the daemon with a real SQLite store and fake platform interfaces.
// Used by go test; depends on modules/config, modules/domain, modules/platform and modules/store.

package daemon

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/config"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

type fakeCounters struct {
	mu sync.Mutex
	m  map[string]domain.Counters
}

func (f *fakeCounters) set(iface string, rx, tx uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[iface] = domain.Counters{RxBytes: rx, TxBytes: tx}
}

func (f *fakeCounters) Read(context.Context) (map[string]domain.Counters, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]domain.Counters, len(f.m))
	for k, v := range f.m {
		out[k] = v
	}
	return out, nil
}

type fakeICMP struct {
	stats domain.PingStats
	err   error
}

func (f fakeICMP) Ping(context.Context, string, int) (domain.PingStats, error) { return f.stats, f.err }

type fakeSink struct {
	mu    sync.Mutex
	calls [][]domain.Metric
	err   error
}

func (s *fakeSink) OnMetrics(_ context.Context, ms []domain.Metric) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, slices.Clone(ms))
	return s.err
}

func (s *fakeSink) batches() [][]domain.Metric {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// closerSink is a sink that also has a Close method.
type closerSink struct {
	*fakeSink
	closes int
	err    error
}

func (s *closerSink) Close(context.Context) error {
	s.closes++
	return s.err
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newClock() *testClock {
	return &testClock{t: time.Now().Add(-time.Hour).Truncate(time.Second).UTC()}
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// netdevConfig enables only the traffic sampler.
func netdevConfig() config.Config {
	cfg := config.Default()
	cfg.Probe.Enabled = false
	return cfg
}

// probeConfig enables only a ping probe of 1.1.1.1.
func probeConfig() config.Config {
	cfg := config.Default()
	cfg.Netdev.Enabled = false
	cfg.Probe.Targets = []config.ProbeTarget{{Kind: config.KindPing, Address: "1.1.1.1", Count: 3}}
	return cfg
}

func baseOptions(t *testing.T, cfg config.Config) Options {
	t.Helper()
	return Options{
		Config:      cfg,
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:       openStore(t),
		NetCounters: &fakeCounters{m: map[string]domain.Counters{"eth0": {RxBytes: 1000, TxBytes: 500}}},
	}
}

func newDaemon(t *testing.T, opts Options) *Daemon {
	t.Helper()
	d, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return d
}

func latest(t *testing.T, st *store.Store, source, name string) []domain.Metric {
	t.Helper()
	ms, err := st.Reader().LatestMetrics(context.Background(), store.MetricFilter{Source: source, Metric: name})
	if err != nil {
		t.Fatalf("LatestMetrics: %v", err)
	}
	return ms
}

func TestRunOnceWritesTrafficMetricsAndRates(t *testing.T) {
	opts := baseOptions(t, netdevConfig())
	clock := newClock()
	counters := opts.NetCounters.(*fakeCounters)
	opts.Clock = clock.Now
	d := newDaemon(t, opts)
	ctx := context.Background()

	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	if got := latest(t, opts.Store, "iface", "rx_bytes"); len(got) != 1 || got[0].Value != 1000 {
		t.Fatalf("rx_bytes = %+v, want one sample of 1000", got)
	}
	if got := latest(t, opts.Store, "iface", "rx_rate"); len(got) != 0 {
		t.Fatalf("rx_rate after one cycle = %+v, want none", got)
	}

	clock.Advance(10 * time.Second)
	counters.set("eth0", 2000, 1500)
	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	if got := latest(t, opts.Store, "iface", "rx_rate"); len(got) != 1 || got[0].Value != 100 {
		t.Errorf("rx_rate = %+v, want 100 B/s", got)
	}
	if got := latest(t, opts.Store, "iface", "tx_rate"); len(got) != 1 || got[0].Value != 100 {
		t.Errorf("tx_rate = %+v, want 100 B/s", got)
	}
	if got := latest(t, opts.Store, "iface", "tx_bytes"); len(got) != 2 {
		t.Errorf("tx_bytes samples = %d, want 2", len(got))
	}
}

func TestRunOnceProbeMetrics(t *testing.T) {
	t.Run("answered", func(t *testing.T) {
		opts := baseOptions(t, probeConfig())
		opts.ICMP = fakeICMP{stats: domain.PingStats{
			Target: "1.1.1.1", Sent: 3, Received: 3, RTTMean: 20 * time.Millisecond,
			Jitter: 2 * time.Millisecond, Method: "icmp-udp",
		}}
		if err := newDaemon(t, opts).RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce: %v", err)
		}
		for name, want := range map[string]float64{"rtt_ms": 20, "loss_percent": 0, "jitter_ms": 2} {
			got := latest(t, opts.Store, "ping", name)
			if len(got) != 1 || got[0].Value != want || got[0].Labels.Get("target") != "1.1.1.1" {
				t.Errorf("%s = %+v, want one sample of %v for 1.1.1.1", name, got, want)
			}
		}
		if got := latest(t, opts.Store, "ping", "ok"); len(got) != 0 {
			t.Errorf("ok = %+v, want none: the sampler reports ok only for a failed ping", got)
		}
	})
	t.Run("failed", func(t *testing.T) {
		opts := baseOptions(t, probeConfig())
		opts.ICMP = fakeICMP{err: errors.New("unreachable")}
		if err := newDaemon(t, opts).RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce: %v", err)
		}
		if got := latest(t, opts.Store, "ping", "ok"); len(got) != 1 || got[0].Value != 0 {
			t.Errorf("ok = %+v, want one sample of 0", got)
		}
		if got := latest(t, opts.Store, "ping", "rtt_ms"); len(got) != 0 {
			t.Errorf("rtt_ms = %+v, want none", got)
		}
	})
}

func TestAlertSinkReceivesWhatWasWritten(t *testing.T) {
	opts := baseOptions(t, netdevConfig())
	sink := &fakeSink{}
	opts.AlertSink = sink
	if err := newDaemon(t, opts).RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	batches := sink.batches()
	if len(batches) != 1 {
		t.Fatalf("sink calls = %d, want 1", len(batches))
	}
	stored, err := opts.Store.Reader().LatestMetrics(context.Background(), store.MetricFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != len(batches[0]) || len(stored) == 0 {
		t.Fatalf("sink got %d metrics, store has %d", len(batches[0]), len(stored))
	}
	names := func(ms []domain.Metric) []string {
		out := make([]string, len(ms))
		for i, m := range ms {
			out[i] = m.Source + "/" + m.Metric + "/" + m.Labels.Get("iface")
		}
		slices.Sort(out)
		return out
	}
	if !slices.Equal(names(stored), names(batches[0])) {
		t.Errorf("sink got %v, store has %v", names(batches[0]), names(stored))
	}
}

func TestAlertSinkErrorDoesNotFailTheCycle(t *testing.T) {
	opts := baseOptions(t, netdevConfig())
	opts.AlertSink = &fakeSink{err: errors.New("sink down")}
	if err := newDaemon(t, opts).RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce = %v, want nil", err)
	}
	if n, err := opts.Store.Reader().CountMetrics(context.Background(), store.MetricFilter{}); err != nil || n == 0 {
		t.Errorf("metrics in store = %d (%v), want some", n, err)
	}
}

func TestRunStopsPromptlyOnCancel(t *testing.T) {
	cfg := netdevConfig()
	cfg.Daemon.SampleInterval = config.Duration(10 * time.Millisecond)
	opts := baseOptions(t, cfg)
	d := newDaemon(t, opts)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()

	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v, want nil after cancel", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not return within 1s of the cancel")
	}
	// The first cycle runs at once, so something was written.
	if n, err := opts.Store.Reader().CountMetrics(context.Background(), store.MetricFilter{}); err != nil || n == 0 {
		t.Errorf("metrics in store = %d (%v), want some", n, err)
	}
}

func TestRunWithCancelledContextReturns(t *testing.T) {
	d := newDaemon(t, baseOptions(t, netdevConfig()))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Run(ctx); err != nil {
		t.Errorf("Run = %v, want nil", err)
	}
}

func TestCloseIsIdempotentAndLeavesTheStoreOpen(t *testing.T) {
	opts := baseOptions(t, netdevConfig())
	sink := &closerSink{fakeSink: &fakeSink{}}
	opts.AlertSink = sink
	d := newDaemon(t, opts)

	for range 2 {
		if err := d.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}
	if sink.closes != 1 {
		t.Errorf("sink closed %d times, want 1", sink.closes)
	}
	if _, err := opts.Store.Reader().CountMetrics(context.Background(), store.MetricFilter{}); err != nil {
		t.Errorf("the store was closed by Daemon.Close: %v", err)
	}
	if err := d.RunOnce(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("RunOnce after Close = %v, want ErrClosed", err)
	}
	if err := d.Run(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("Run after Close = %v, want ErrClosed", err)
	}
}

func TestCloseReportsSinkError(t *testing.T) {
	opts := baseOptions(t, netdevConfig())
	opts.AlertSink = &closerSink{fakeSink: &fakeSink{}, err: errors.New("stuck")}
	if err := newDaemon(t, opts).Close(); err == nil || !strings.Contains(err.Error(), "stuck") {
		t.Errorf("Close = %v, want the sink error", err)
	}
}

func TestCloseWithoutSink(t *testing.T) {
	d := newDaemon(t, baseOptions(t, netdevConfig()))
	if err := d.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

func TestNewRejectsMissingDependencies(t *testing.T) {
	multi := config.Default()
	multi.Netdev.Enabled = false
	multi.Probe.Targets = []config.ProbeTarget{
		{Kind: config.KindPing, Address: "1.1.1.1"},
		{Kind: config.KindDNS, Address: "example.com"},
		{Kind: config.KindHTTP, Address: "https://example.com"},
	}
	onlyDNS := multi
	onlyDNS.Probe.Targets = multi.Probe.Targets[1:2]
	onlyHTTP := multi
	onlyHTTP.Probe.Targets = multi.Probe.Targets[2:3]

	tests := []struct {
		name   string
		mutate func(*Options)
		cfg    config.Config
		want   string
	}{
		{"no ICMP for a ping target", func(o *Options) {}, probeConfig(), "platform.ICMPSender"},
		{"no DNS for a dns target", func(o *Options) { o.ICMP = fakeICMP{} }, onlyDNS, "platform.DNSResolver"},
		{"no HTTP for an http target", func(o *Options) { o.ICMP = fakeICMP{} }, onlyHTTP, "platform.HTTPProber"},
		{"no net counters", func(o *Options) { o.NetCounters = nil }, netdevConfig(), "platform.NetCounters"},
		{"no logger", func(o *Options) { o.Logger = nil }, netdevConfig(), "logger is required"},
		{"no store", func(o *Options) { o.Store = nil }, netdevConfig(), "store is required"},
		{
			"invalid config",
			func(o *Options) { o.Config.Daemon.LogLevel = "loud" },
			netdevConfig(),
			"daemon.log_level",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts := baseOptions(t, tc.cfg)
			tc.mutate(&opts)
			d, err := New(opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("New = (%v, %v), want an error containing %q", d, err, tc.want)
			}
		})
	}

	t.Run("ping target is fine when probes are disabled", func(t *testing.T) {
		cfg := probeConfig()
		cfg.Probe.Enabled = false
		if _, err := New(baseOptions(t, cfg)); err != nil {
			t.Errorf("New: %v", err)
		}
	})
}

func TestNewRejectsReadOnlyStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	rw, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := rw.Close(); err != nil {
		t.Fatal(err)
	}
	ro, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ro.Close() })

	opts := baseOptions(t, netdevConfig())
	opts.Store = ro
	if _, err := New(opts); !errors.Is(err, store.ErrReadOnly) {
		t.Errorf("New = %v, want store.ErrReadOnly", err)
	}
}
