// modules/daemon/daemon_test.go
// Tests for the daemon with a real SQLite store and fake platform interfaces.
// Used by go test; depends on modules/config, modules/domain, modules/geo, modules/platform and modules/store.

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
	"github.com/dansrubio/dsrnet-sentinel/modules/geo"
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

// fakeARPScanner returns a programmed sequence of scans, one per call; the
// last scan repeats once the sequence is exhausted.
type fakeARPScanner struct {
	mu    sync.Mutex
	scans [][]domain.Device
	err   error
	calls int
}

func (f *fakeARPScanner) Scan(context.Context, string) ([]domain.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if len(f.scans) == 0 {
		return nil, nil
	}
	i := f.calls
	f.calls++
	if i >= len(f.scans) {
		i = len(f.scans) - 1
	}
	return slices.Clone(f.scans[i]), nil
}

// fakeEventSink records the event batches handed to OnEvents.
type fakeEventSink struct {
	*fakeSink
	mu        sync.Mutex
	eventSets [][]domain.Event
	err       error
}

func (s *fakeEventSink) OnEvents(_ context.Context, evs []domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.eventSets = append(s.eventSets, slices.Clone(evs))
	return s.err
}

func (s *fakeEventSink) events() [][]domain.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.eventSets)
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
	cfg.Lan.Enabled = false
	return cfg
}

// probeConfig enables only a ping probe of 1.1.1.1.
func probeConfig() config.Config {
	cfg := config.Default()
	cfg.Netdev.Enabled = false
	cfg.Lan.Enabled = false
	cfg.Probe.Targets = []config.ProbeTarget{{Kind: config.KindPing, Address: "1.1.1.1", Count: 3}}
	return cfg
}

// lanConfig enables only the LAN scanner.
func lanConfig() config.Config {
	cfg := config.Default()
	cfg.Netdev.Enabled = false
	cfg.Probe.Enabled = false
	cfg.Lan.Enabled = true
	return cfg
}

// geoConfig enables only the geo sampler, with a short cache TTL so tests can
// expire the cached entry by advancing the clock.
func geoConfig() config.Config {
	cfg := config.Default()
	cfg.Netdev.Enabled = false
	cfg.Probe.Enabled = false
	cfg.Lan.Enabled = false
	cfg.Privacy.PublicIP = true
	cfg.Geo.CacheTTL = config.Duration(10 * time.Minute)
	return cfg
}

type fakeGeoProvider struct {
	mu    sync.Mutex
	info  geo.GeoInfo
	err   error
	calls int
}

func (f *fakeGeoProvider) Lookup(_ context.Context, _ string) (geo.GeoInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.info, f.err
}

func (f *fakeGeoProvider) set(info geo.GeoInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.info = info
	f.err = nil
}

func (f *fakeGeoProvider) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func geoInfo(ip string) geo.GeoInfo {
	return geo.GeoInfo{
		Success: true, IP: ip, Country: "United States", CountryCode: "US",
		City: "Mountain View", Region: "California", ASN: "AS15169", Org: "Google LLC",
		Latitude: 37.386, Longitude: -122.0838,
	}
}

func geoOptions(t *testing.T, cfg config.Config, prov *fakeGeoProvider) (Options, *testClock) {
	t.Helper()
	opts := baseOptions(t, cfg)
	clock := newClock()
	opts.Clock = clock.Now
	opts.GeoProvider = prov
	return opts, clock
}

func geoEvents(t *testing.T, st *store.Store) []domain.Event {
	t.Helper()
	evs, err := st.Reader().Events(context.Background(), store.EventFilter{Type: "public_ip_changed"})
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	return evs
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
	multi.Lan.Enabled = false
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

var (
	lanDevA = domain.Device{IP: "192.168.1.10", MAC: "aa:bb:cc:dd:ee:0a", Iface: "eth0"}
	lanDevB = domain.Device{IP: "192.168.1.11", MAC: "aa:bb:cc:dd:ee:0b", Iface: "eth0"}
)

func lanEvents(t *testing.T, st *store.Store) []domain.Event {
	t.Helper()
	evs, err := st.Reader().Events(context.Background(), store.EventFilter{})
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	return evs
}

func TestLanFirstScanWritesMetricsWithoutEvents(t *testing.T) {
	opts := baseOptions(t, lanConfig())
	opts.ARPScanner = &fakeARPScanner{scans: [][]domain.Device{{lanDevA}}}
	opts.Clock = newClock().Now
	d := newDaemon(t, opts)
	if d.lan == nil {
		t.Fatal("lan sampler is nil, want one built")
	}
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	present := latest(t, opts.Store, "lan", "device_present")
	if len(present) != 1 || present[0].Value != 1 || present[0].Labels.Get("mac") != lanDevA.MAC {
		t.Errorf("device_present = %+v, want one sample of 1 for %s", present, lanDevA.MAC)
	}
	count := latest(t, opts.Store, "lan", "device_count")
	if len(count) != 1 || count[0].Value != 1 {
		t.Errorf("device_count = %+v, want one sample of 1", count)
	}
	if evs := lanEvents(t, opts.Store); len(evs) != 0 {
		t.Errorf("events after the first scan = %+v, want none (first-scan suppression)", evs)
	}
}

func TestLanAppearedEventStoredAndDispatched(t *testing.T) {
	opts := baseOptions(t, lanConfig())
	sink := &fakeEventSink{fakeSink: &fakeSink{}}
	opts.AlertSink = sink
	opts.ARPScanner = &fakeARPScanner{scans: [][]domain.Device{{lanDevA}, {lanDevA, lanDevB}}}
	clock := newClock()
	opts.Clock = clock.Now
	d := newDaemon(t, opts)
	ctx := context.Background()

	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	if sets := sink.events(); len(sets) != 0 {
		t.Fatalf("OnEvents calls after the first scan = %d, want 0", len(sets))
	}
	clock.Advance(time.Minute)
	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	evs := lanEvents(t, opts.Store)
	if len(evs) != 1 || evs[0].Type != "device_appeared" || evs[0].Labels.Get("mac") != lanDevB.MAC {
		t.Fatalf("stored events = %+v, want one device_appeared for %s", evs, lanDevB.MAC)
	}
	if present := latest(t, opts.Store, "lan", "device_present"); len(present) != 3 {
		t.Errorf("device_present samples = %d, want 3 (1 + 2)", len(present))
	}
	sets := sink.events()
	if len(sets) != 1 || len(sets[0]) != 1 || sets[0][0].Labels.Get("mac") != lanDevB.MAC {
		t.Errorf("OnEvents sets = %+v, want one batch with the appeared event", sets)
	}
}

func TestLanWithPlainSinkStoresEventWithoutDispatch(t *testing.T) {
	opts := baseOptions(t, lanConfig())
	sink := &fakeSink{}
	opts.AlertSink = sink
	opts.ARPScanner = &fakeARPScanner{scans: [][]domain.Device{{lanDevA}, {lanDevA, lanDevB}}}
	clock := newClock()
	opts.Clock = clock.Now
	d := newDaemon(t, opts)
	ctx := context.Background()

	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	clock.Advance(time.Minute)
	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	evs := lanEvents(t, opts.Store)
	if len(evs) != 1 || evs[0].Type != "device_appeared" {
		t.Errorf("stored events = %+v, want one device_appeared", evs)
	}
	if batches := sink.batches(); len(batches) != 2 {
		t.Errorf("OnMetrics batches = %d, want 2 (one per scan)", len(batches))
	}
}

func TestNewRejectsLanWithoutARPScanner(t *testing.T) {
	opts := baseOptions(t, lanConfig())
	if _, err := New(opts); err == nil || !strings.Contains(err.Error(), "lan enabled but ARPScanner is nil") {
		t.Errorf("New = %v, want the ARPScanner error", err)
	}
}

func TestLanDisabledNeverScans(t *testing.T) {
	opts := baseOptions(t, netdevConfig())
	opts.ARPScanner = &fakeARPScanner{err: errors.New("must not be called")}
	d := newDaemon(t, opts)
	if d.lan != nil {
		t.Fatal("lan sampler built despite [lan] being disabled")
	}
	if err := d.lanOnce(context.Background()); err != nil {
		t.Errorf("lanOnce with LAN disabled = %v, want nil", err)
	}
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if got := latest(t, opts.Store, "lan", "device_present"); len(got) != 0 {
		t.Errorf("lan metrics = %+v, want none", got)
	}
}

func TestGeoFirstLookupWritesMetricsWithoutEvent(t *testing.T) {
	prov := &fakeGeoProvider{info: geoInfo("203.0.113.7")}
	opts, _ := geoOptions(t, geoConfig(), prov)
	d := newDaemon(t, opts)
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	got := latest(t, opts.Store, "geo", "geo_info")
	if len(got) != 1 {
		t.Fatalf("geo_info = %+v, want one sample", got)
	}
	if ip := got[0].Labels.Get("ip"); ip != "203.0.113.7" {
		t.Errorf("ip label = %q, want 203.0.113.7", ip)
	}
	if asn := got[0].Labels.Get("asn"); asn != "AS15169" {
		t.Errorf("asn label = %q, want AS15169", asn)
	}
	if country := got[0].Labels.Get("country"); country != "" {
		t.Errorf("country label = %q, want empty with privacy.geo off", country)
	}
	if got := latest(t, opts.Store, "geo", "geo_latitude"); len(got) != 0 {
		t.Errorf("geo_latitude = %+v, want none with privacy.geo off", got)
	}
	if evs := geoEvents(t, opts.Store); len(evs) != 0 {
		t.Errorf("public_ip_changed events = %+v, want none on the first lookup", evs)
	}
}

func TestGeoPublicIPChangedEvent(t *testing.T) {
	prov := &fakeGeoProvider{info: geoInfo("203.0.113.7")}
	opts, clock := geoOptions(t, geoConfig(), prov)
	d := newDaemon(t, opts)
	ctx := context.Background()
	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	prov.set(geoInfo("203.0.113.9"))
	clock.Advance(11 * time.Minute) // expire the cached entry (TTL 10m)
	if err := d.RunOnce(ctx); err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	if calls := prov.callCount(); calls != 2 {
		t.Errorf("provider calls = %d, want 2", calls)
	}
	evs := geoEvents(t, opts.Store)
	if len(evs) != 1 {
		t.Fatalf("public_ip_changed events = %+v, want one", evs)
	}
	if old, newIP := evs[0].Labels.Get("old_ip"), evs[0].Labels.Get("new_ip"); old != "203.0.113.7" || newIP != "203.0.113.9" {
		t.Errorf("event labels old_ip=%q new_ip=%q, want 203.0.113.7 -> 203.0.113.9", old, newIP)
	}
	if evs[0].EndedAt == nil {
		t.Error("public_ip_changed event is still open, want it closed in the same tick")
	}
	found := false
	for _, m := range latest(t, opts.Store, "geo", "geo_info") {
		if m.Labels.Get("ip") == "203.0.113.9" {
			found = true
		}
	}
	if !found {
		t.Error("no geo_info sample with the new ip 203.0.113.9")
	}
}

func TestGeoEnabledWritesCoordinates(t *testing.T) {
	cfg := geoConfig()
	cfg.Privacy.Geo = true
	prov := &fakeGeoProvider{info: geoInfo("203.0.113.7")}
	opts, _ := geoOptions(t, cfg, prov)
	d := newDaemon(t, opts)
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	got := latest(t, opts.Store, "geo", "geo_info")
	if len(got) != 1 || got[0].Labels.Get("country") != "United States" {
		t.Fatalf("geo_info = %+v, want one sample with country United States", got)
	}
	if lat := latest(t, opts.Store, "geo", "geo_latitude"); len(lat) != 1 || lat[0].Value != 37.386 {
		t.Errorf("geo_latitude = %+v, want one sample of 37.386", lat)
	}
	if lon := latest(t, opts.Store, "geo", "geo_longitude"); len(lon) != 1 || lon[0].Value != -122.0838 {
		t.Errorf("geo_longitude = %+v, want one sample of -122.0838", lon)
	}
}

func TestGeoLookupErrorIsNonFatal(t *testing.T) {
	prov := &fakeGeoProvider{err: errors.New("boom")}
	opts, _ := geoOptions(t, geoConfig(), prov)
	d := newDaemon(t, opts)
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce with a failing provider = %v, want nil", err)
	}
	if got := latest(t, opts.Store, "geo", "geo_info"); len(got) != 0 {
		t.Errorf("geo_info = %+v, want none", got)
	}
	if evs := geoEvents(t, opts.Store); len(evs) != 0 {
		t.Errorf("public_ip_changed events = %+v, want none", evs)
	}
}

func TestNewRejectsGeoWithoutProvider(t *testing.T) {
	opts := baseOptions(t, geoConfig())
	if _, err := New(opts); err == nil || !strings.Contains(err.Error(), "geo enabled but GeoProvider is nil") {
		t.Errorf("New = %v, want the GeoProvider error", err)
	}
}

func TestGeoDisabledNeverLooksUp(t *testing.T) {
	cfg := geoConfig()
	cfg.Privacy.PublicIP = false // both privacy flags off
	prov := &fakeGeoProvider{err: errors.New("must not be called")}
	opts, _ := geoOptions(t, cfg, prov)
	d := newDaemon(t, opts)
	if d.geoSvc != nil {
		t.Fatal("geo service built despite geo and public_ip being disabled")
	}
	if err := d.geoOnce(context.Background()); err != nil {
		t.Errorf("geoOnce with geo disabled = %v, want nil", err)
	}
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if calls := prov.callCount(); calls != 0 {
		t.Errorf("provider calls = %d, want 0", calls)
	}
	if got := latest(t, opts.Store, "geo", "geo_info"); len(got) != 0 {
		t.Errorf("geo metrics = %+v, want none", got)
	}
}
