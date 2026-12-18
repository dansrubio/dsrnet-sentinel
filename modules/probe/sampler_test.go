// modules/probe/sampler_test.go
// Tests for the probe Sampler with fake probes and a fake clock.
// Run by developers and CI; depends on modules/probe, modules/domain and modules/platform.

package probe

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))

func fixedClock() time.Time { return t0 }

// fakeICMP answers from stats and errs by host, and counts concurrent calls.
type fakeICMP struct {
	stats map[string]domain.PingStats
	errs  map[string]error
	delay time.Duration

	running, peak atomic.Int32
}

func (f *fakeICMP) Ping(ctx context.Context, host string, count int) (domain.PingStats, error) {
	n := f.running.Add(1)
	defer f.running.Add(-1)
	for {
		peak := f.peak.Load()
		if n <= peak || f.peak.CompareAndSwap(peak, n) {
			break
		}
	}
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return domain.PingStats{}, ctx.Err()
		}
	}
	if err := f.errs[host]; err != nil {
		return domain.PingStats{}, err
	}
	return f.stats[host], nil
}

type fakeDNS struct {
	res  map[string]domain.DNSResult
	errs map[string]error
}

func (f *fakeDNS) Lookup(_ context.Context, host, _ string) (domain.DNSResult, error) {
	if err := f.errs[host]; err != nil {
		return domain.DNSResult{}, err
	}
	return f.res[host], nil
}

type fakeHTTP struct {
	res  map[string]domain.HTTPResult
	errs map[string]error
}

func (f *fakeHTTP) Probe(_ context.Context, url string) (domain.HTTPResult, error) {
	if err := f.errs[url]; err != nil {
		return domain.HTTPResult{}, err
	}
	return f.res[url], nil
}

func newFakes() (*fakeICMP, *fakeDNS, *fakeHTTP) {
	icmp := &fakeICMP{
		stats: map[string]domain.PingStats{
			"1.1.1.1": {
				Target: "1.1.1.1", Method: "icmp-udp", LossPercent: 33.5,
				RTTMean: 12500 * time.Microsecond, Jitter: 2 * time.Millisecond,
			},
		},
		errs: map[string]error{},
	}
	dns := &fakeDNS{
		res: map[string]domain.DNSResult{
			"example.com":      {OK: true, Duration: 8 * time.Millisecond},
			"nxdomain.invalid": {OK: false, Duration: 4 * time.Millisecond},
		},
		errs: map[string]error{},
	}
	http := &fakeHTTP{
		res: map[string]domain.HTTPResult{
			"https://example.com": {Status: 204, OK: true, Duration: 120 * time.Millisecond},
		},
		errs: map[string]error{},
	}
	return icmp, dns, http
}

// find returns the single metric with this source, name and label value.
func find(t *testing.T, ms []domain.Metric, source, name string, labels domain.Labels) domain.Metric {
	t.Helper()
	var found []domain.Metric
	for _, m := range ms {
		if m.Source == source && m.Metric == name && m.Labels.Equal(labels) {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s/%s %v: found %d metrics in %v", source, name, labels, len(found), ms)
	}
	return found[0]
}

func TestSampleProducesMetricsForEachKind(t *testing.T) {
	icmp, dns, http := newFakes()
	s, err := NewSampler(icmp, dns, http, []Target{
		{Kind: "ping", Address: "1.1.1.1"},
		{Kind: "dns", Address: "example.com", Resolver: "9.9.9.9"},
		{Kind: "http", Address: "https://example.com"},
	}, WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 8 {
		t.Fatalf("got %d metrics, want 8: %v", len(ms), ms)
	}
	for _, m := range ms {
		if !m.Timestamp.Equal(t0) || m.Timestamp.Location() != time.UTC {
			t.Errorf("timestamp = %v, want %v in UTC", m.Timestamp, t0.UTC())
		}
	}

	ping := domain.Labels{"target": "1.1.1.1"}
	rtt := find(t, ms, "ping", "rtt_ms", domain.Labels{"target": "1.1.1.1", "method": "icmp-udp"})
	checks := []struct {
		name string
		got  float64
		want float64
	}{
		{"rtt_ms", rtt.Value, 12.5},
		{"loss_percent", find(t, ms, "ping", "loss_percent", ping).Value, 33.5},
		{"jitter_ms", find(t, ms, "ping", "jitter_ms", ping).Value, 2},
		{"dns duration_ms", find(t, ms, "dns", "duration_ms",
			domain.Labels{"host": "example.com", "resolver": "9.9.9.9"}).Value, 8},
		{"dns ok", find(t, ms, "dns", "ok",
			domain.Labels{"host": "example.com", "resolver": "9.9.9.9"}).Value, 1},
		{"http duration_ms", find(t, ms, "http", "duration_ms",
			domain.Labels{"url": "https://example.com"}).Value, 120},
		{"http status", find(t, ms, "http", "status",
			domain.Labels{"url": "https://example.com"}).Value, 204},
		{"http ok", find(t, ms, "http", "ok",
			domain.Labels{"url": "https://example.com"}).Value, 1},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestDNSAnswerWithoutResultIsNotOK(t *testing.T) {
	icmp, dns, http := newFakes()
	s, err := NewSampler(icmp, dns, http,
		[]Target{{Kind: "dns", Address: "nxdomain.invalid"}}, WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	labels := domain.Labels{"host": "nxdomain.invalid", "resolver": ""}
	if v := find(t, ms, "dns", "ok", labels).Value; v != 0 {
		t.Errorf("ok = %v, want 0", v)
	}
}

func TestFailingTargetDoesNotAbortOthers(t *testing.T) {
	icmp, dns, http := newFakes()
	icmp.errs["bad.host"] = errors.New("permission denied")
	dns.errs["broken.example"] = errors.New("resolver down")
	http.errs["https://down.example"] = errors.New("refused")

	s, err := NewSampler(icmp, dns, http, []Target{
		{Kind: "ping", Address: "bad.host"},
		{Kind: "ping", Address: "1.1.1.1"},
		{Kind: "dns", Address: "broken.example"},
		{Kind: "http", Address: "https://down.example"},
		{Kind: "http", Address: "https://example.com"},
	}, WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatalf("a failing target must not fail Sample: %v", err)
	}

	for _, m := range []domain.Metric{
		find(t, ms, "ping", "ok", domain.Labels{"target": "bad.host"}),
		find(t, ms, "dns", "ok", domain.Labels{"host": "broken.example", "resolver": ""}),
		find(t, ms, "http", "ok", domain.Labels{"url": "https://down.example"}),
	} {
		if m.Value != 0 {
			t.Errorf("%s ok = %v, want 0", m.Source, m.Value)
		}
	}
	// Only "ok" is emitted for a failed probe.
	if n := len(ms); n != 1+3+1+1+3 {
		t.Errorf("got %d metrics: %v", n, ms)
	}
	find(t, ms, "ping", "rtt_ms", domain.Labels{"target": "1.1.1.1", "method": "icmp-udp"})
	find(t, ms, "http", "status", domain.Labels{"url": "https://example.com"})
}

func TestOutputOrderIsDeterministic(t *testing.T) {
	icmp, dns, http := newFakes()
	targets := []Target{
		{Kind: "http", Address: "https://example.com"},
		{Kind: "dns", Address: "example.com", Resolver: "9.9.9.9"},
		{Kind: "dns", Address: "example.com", Resolver: "8.8.8.8"},
		{Kind: "ping", Address: "1.1.1.1"},
		{Kind: "dns", Address: "example.com"},
	}
	s, err := NewSampler(icmp, dns, http, targets, WithClock(fixedClock), WithMaxConcurrency(8))
	if err != nil {
		t.Fatal(err)
	}

	first, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for i := range first[1:] {
		a, b := first[i], first[i+1]
		if compareMetrics(a, b) > 0 {
			t.Fatalf("metrics %d and %d are out of order: %+v, %+v", i, i+1, a, b)
		}
	}
	for run := 0; run < 20; run++ {
		again, err := s.Sample(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(again) != len(first) {
			t.Fatalf("run %d: %d metrics, want %d", run, len(again), len(first))
		}
		for i := range first {
			if first[i].Source != again[i].Source || first[i].Metric != again[i].Metric ||
				!first[i].Labels.Equal(again[i].Labels) || first[i].Value != again[i].Value {
				t.Fatalf("run %d: metric %d differs: %+v vs %+v", run, i, first[i], again[i])
			}
		}
	}
	// The three DNS targets differ only by resolver: the label string breaks the tie.
	var resolvers []string
	for _, m := range first {
		if m.Source == "dns" && m.Metric == "ok" {
			resolvers = append(resolvers, m.Labels["resolver"])
		}
	}
	if len(resolvers) != 3 || resolvers[0] != "" || resolvers[1] != "8.8.8.8" || resolvers[2] != "9.9.9.9" {
		t.Errorf("resolver order = %q", resolvers)
	}
}

func TestNewSamplerValidation(t *testing.T) {
	icmp, dns, http := newFakes()
	tests := map[string]struct {
		target Target
		noICMP bool
	}{
		"unknown kind":  {target: Target{Kind: "tcp", Address: "x"}},
		"empty kind":    {target: Target{Address: "x"}},
		"empty address": {target: Target{Kind: "ping"}},
		"blank address": {target: Target{Kind: "http", Address: "  "}},
		"missing probe": {target: Target{Kind: "ping", Address: "x"}, noICMP: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var sender platform.ICMPSender = icmp
			if tt.noICMP {
				sender = nil
			}
			if _, err := NewSampler(sender, dns, http, []Target{tt.target}); err == nil {
				t.Fatal("expected an error")
			}
		})
	}

	s, err := NewSampler(icmp, dns, http, nil)
	if err != nil {
		t.Fatalf("no targets is valid: %v", err)
	}
	if ms, err := s.Sample(context.Background()); err != nil || len(ms) != 0 {
		t.Errorf("Sample() = %v, %v", ms, err)
	}
}

func TestNewSamplerNamesTheOffendingTarget(t *testing.T) {
	icmp, dns, http := newFakes()
	_, err := NewSampler(icmp, dns, http, []Target{
		{Kind: "ping", Address: "ok"},
		{Kind: "carrier-pigeon", Address: "far.away"},
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"target 1", "carrier-pigeon", "far.away"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestConcurrencyLimit(t *testing.T) {
	for _, limit := range []int{1, 3} {
		icmp, dns, http := newFakes()
		icmp.delay = 20 * time.Millisecond
		var targets []Target
		for i := 0; i < 10; i++ {
			targets = append(targets, Target{Kind: "ping", Address: "1.1.1.1"})
		}
		s, err := NewSampler(icmp, dns, http, targets, WithClock(fixedClock), WithMaxConcurrency(limit))
		if err != nil {
			t.Fatal(err)
		}
		ms, err := s.Sample(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(ms) != 30 {
			t.Errorf("limit %d: got %d metrics, want 30", limit, len(ms))
		}
		if peak := int(icmp.peak.Load()); peak > limit || peak < 1 {
			t.Errorf("limit %d: peak concurrency = %d", limit, peak)
		}
		if limit > 1 && icmp.peak.Load() < 2 {
			t.Errorf("limit %d: probes did not run concurrently", limit)
		}
	}
}

func TestDefaultConcurrencyIsFour(t *testing.T) {
	icmp, dns, http := newFakes()
	s, err := NewSampler(icmp, dns, http, nil, WithMaxConcurrency(0)) // ignored
	if err != nil {
		t.Fatal(err)
	}
	if s.maxConc != 4 {
		t.Errorf("maxConc = %d, want 4", s.maxConc)
	}
}

func TestContextCancellation(t *testing.T) {
	icmp, dns, http := newFakes()
	icmp.delay = time.Minute // a ping only ends when ctx does
	var targets []Target
	for i := 0; i < 6; i++ {
		targets = append(targets, Target{Kind: "ping", Address: "1.1.1.1"})
	}
	targets = append(targets, Target{Kind: "dns", Address: "example.com"})
	s, err := NewSampler(icmp, dns, http, targets, WithClock(fixedClock), WithMaxConcurrency(2))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	ms, err := s.Sample(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("took %v, cancellation should stop the run quickly", elapsed)
	}
	if peak := icmp.peak.Load(); peak > 2 {
		t.Errorf("peak concurrency = %d, want at most 2", peak)
	}
	for _, m := range ms {
		if m.Source == "ping" && m.Metric == "ok" {
			t.Errorf("a cancelled probe must not be reported as a failure: %+v", m)
		}
	}
}

func TestAlreadyCanceledContextStartsNothing(t *testing.T) {
	icmp, dns, http := newFakes()
	s, err := NewSampler(icmp, dns, http,
		[]Target{{Kind: "ping", Address: "1.1.1.1"}}, WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ms, err := s.Sample(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if len(ms) != 0 || icmp.peak.Load() != 0 {
		t.Errorf("metrics = %v, peak = %d; nothing should run", ms, icmp.peak.Load())
	}
}
