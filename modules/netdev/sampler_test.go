// modules/netdev/sampler_test.go
// Tests for the traffic Sampler with a fake counters reader and a fake clock.
// Run by developers and CI; depends on modules/netdev, modules/domain and modules/platform.

package netdev

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// fakeCounters returns whatever readings and err hold at the time of the call.
type fakeCounters struct {
	readings map[string]domain.Counters
	err      error
}

func (f *fakeCounters) Read(context.Context) (map[string]domain.Counters, error) {
	return f.readings, f.err
}

// fakeClock advances only when the test says so.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// byKey indexes metrics as "iface/metric".
func byKey(t *testing.T, ms []domain.Metric) map[string]domain.Metric {
	t.Helper()
	out := make(map[string]domain.Metric, len(ms))
	for _, m := range ms {
		key := m.Labels["iface"] + "/" + m.Metric
		if _, dup := out[key]; dup {
			t.Fatalf("duplicate metric %s", key)
		}
		out[key] = m
	}
	return out
}

func TestFirstSampleHasOnlyCumulativeMetrics(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{"eth0": {RxBytes: 100, TxBytes: 200}}}
	clock := &fakeClock{t: t0}
	s := NewSampler(fc, WithClock(clock.now))

	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := byKey(t, ms)
	if len(got) != 2 {
		t.Fatalf("got %d metrics, want 2: %v", len(got), ms)
	}
	if got["eth0/rx_bytes"].Value != 100 || got["eth0/tx_bytes"].Value != 200 {
		t.Errorf("unexpected values: %v", ms)
	}
	for _, m := range ms {
		if m.Source != "iface" || !m.Timestamp.Equal(t0) || m.Timestamp.Location() != time.UTC {
			t.Errorf("bad source or timestamp: %+v", m)
		}
	}
}

func TestSecondSampleComputesRates(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{"eth0": {RxBytes: 1000, TxBytes: 5000}}}
	clock := &fakeClock{t: t0}
	s := NewSampler(fc, WithClock(clock.now))
	if _, err := s.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}

	clock.t = t0.Add(2 * time.Second)
	fc.readings = map[string]domain.Counters{"eth0": {RxBytes: 3000, TxBytes: 5500}}
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := byKey(t, ms)
	if len(got) != 4 {
		t.Fatalf("got %d metrics, want 4: %v", len(got), ms)
	}
	if v := got["eth0/rx_rate"].Value; v != 1000 { // 2000 bytes in 2 s
		t.Errorf("rx_rate = %v, want 1000", v)
	}
	if v := got["eth0/tx_rate"].Value; v != 250 { // 500 bytes in 2 s
		t.Errorf("tx_rate = %v, want 250", v)
	}
	if v := got["eth0/rx_bytes"].Value; v != 3000 {
		t.Errorf("rx_bytes = %v, want 3000", v)
	}
	if rate := got["eth0/rx_rate"]; rate.Labels.Get("iface") != "eth0" || len(rate.Labels) != 1 {
		t.Errorf("labels = %v, want only iface=eth0", rate.Labels)
	}
}

func TestCounterResetSkipsOnlyTheAffectedRate(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{
		"eth0": {RxBytes: 1000, TxBytes: 1000},
		"eth1": {RxBytes: 1000, TxBytes: 1000},
	}}
	clock := &fakeClock{t: t0}
	s := NewSampler(fc, WithClock(clock.now))
	if _, err := s.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}

	clock.t = t0.Add(time.Second)
	fc.readings = map[string]domain.Counters{
		"eth0": {RxBytes: 10, TxBytes: 1100},   // rx went back
		"eth1": {RxBytes: 1100, TxBytes: 1100}, // normal
	}
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := byKey(t, ms)
	if _, ok := got["eth0/rx_rate"]; ok {
		t.Error("eth0 rx_rate emitted after a counter reset")
	}
	if got["eth0/tx_rate"].Value != 100 {
		t.Errorf("eth0 tx_rate = %v, want 100", got["eth0/tx_rate"].Value)
	}
	if got["eth1/rx_rate"].Value != 100 {
		t.Errorf("eth1 rx_rate = %v, want 100", got["eth1/rx_rate"].Value)
	}

	// After the reset the new value is the baseline: rates come back.
	clock.t = t0.Add(2 * time.Second)
	fc.readings["eth0"] = domain.Counters{RxBytes: 60, TxBytes: 1100}
	ms, err = s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v := byKey(t, ms)["eth0/rx_rate"].Value; v != 50 {
		t.Errorf("rx_rate after reset = %v, want 50", v)
	}
}

func TestNoRateWhenClockDoesNotAdvance(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{"eth0": {RxBytes: 1, TxBytes: 1}}}
	clock := &fakeClock{t: t0}
	s := NewSampler(fc, WithClock(clock.now))
	for range 2 {
		ms, err := s.Sample(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(ms) != 2 {
			t.Errorf("got %d metrics, want 2 without rates", len(ms))
		}
	}
}

func TestNewInterfaceHasNoRateOnItsFirstSample(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{"eth0": {}}}
	clock := &fakeClock{t: t0}
	s := NewSampler(fc, WithClock(clock.now))
	if _, err := s.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}

	clock.t = t0.Add(time.Second)
	fc.readings = map[string]domain.Counters{"eth0": {RxBytes: 10}, "eth1": {RxBytes: 99}}
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := byKey(t, ms)
	if _, ok := got["eth1/rx_rate"]; ok {
		t.Error("eth1 rx_rate emitted without a previous reading")
	}
	if _, ok := got["eth0/rx_rate"]; !ok {
		t.Error("eth0 rx_rate missing")
	}
}

func TestExcludeByNameAndPrefix(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{
		"eth0": {}, "eth1": {}, "ppp0": {}, "ppp1": {}, "keep0": {},
	}}
	s := NewSampler(fc, WithExclude("eth1"), WithExcludePrefixes("ppp"))
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := byKey(t, ms)
	for _, name := range []string{"eth0", "keep0"} {
		if _, ok := got[name+"/rx_bytes"]; !ok {
			t.Errorf("%s missing", name)
		}
	}
	for _, name := range []string{"eth1", "ppp0", "ppp1"} {
		if _, ok := got[name+"/rx_bytes"]; ok {
			t.Errorf("%s should be excluded", name)
		}
	}
}

func TestDefaultExclusions(t *testing.T) {
	excluded := []string{
		"lo", "docker0", "veth1a2b", "br-1234", "wg0", "tailscale0", "tun0",
		"tap0", "virbr0", "cni0", "flannel.1", "calico123", "dummy0",
	}
	readings := map[string]domain.Counters{"eth0": {}, "wlan0": {}, "enp3s0": {}}
	for _, name := range excluded {
		readings[name] = domain.Counters{}
	}

	s := NewSampler(&fakeCounters{readings: readings})
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := byKey(t, ms)
	if len(got) != 6 { // 3 interfaces x rx_bytes, tx_bytes
		t.Errorf("got %d metrics, want 6: %v", len(got), ms)
	}
	for _, name := range excluded {
		if _, ok := got[name+"/rx_bytes"]; ok {
			t.Errorf("%s should be excluded by default", name)
		}
	}
}

func TestOptionsDoNotRemoveDefaults(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{"lo": {}, "docker0": {}, "eth0": {}}}
	s := NewSampler(fc, WithExclude("eth9"), WithExcludePrefixes("x"))
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := byKey(t, ms)
	if len(got) != 2 || got["eth0/rx_bytes"].Metric == "" {
		t.Errorf("only eth0 should remain: %v", ms)
	}
}

func TestSampleReturnsReadError(t *testing.T) {
	boom := errors.New("boom")
	s := NewSampler(&fakeCounters{err: boom})
	ms, err := s.Sample(context.Background())
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
	if ms != nil {
		t.Errorf("metrics = %v, want nil", ms)
	}
}

func TestReadErrorKeepsPreviousReading(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{"eth0": {RxBytes: 1000}}}
	clock := &fakeClock{t: t0}
	s := NewSampler(fc, WithClock(clock.now))
	if _, err := s.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}

	clock.t = t0.Add(time.Second)
	fc.err = errors.New("temporary")
	if _, err := s.Sample(context.Background()); err == nil {
		t.Fatal("expected an error")
	}

	clock.t = t0.Add(4 * time.Second)
	fc.err = nil
	fc.readings = map[string]domain.Counters{"eth0": {RxBytes: 4000}}
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v := byKey(t, ms)["eth0/rx_rate"].Value; v != 750 { // 3000 bytes since t0+0, over 4 s
		t.Errorf("rx_rate = %v, want 750", v)
	}
}

func TestOutputIsSortedByInterface(t *testing.T) {
	fc := &fakeCounters{readings: map[string]domain.Counters{"c0": {}, "a0": {}, "b0": {}}}
	s := NewSampler(fc)
	ms, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, m := range ms {
		if m.Metric == "rx_bytes" {
			order = append(order, m.Labels["iface"])
		}
	}
	if len(order) != 3 || order[0] != "a0" || order[1] != "b0" || order[2] != "c0" {
		t.Errorf("order = %v", order)
	}
}
