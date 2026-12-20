// modules/devices/sampler_test.go
// Tests for the LAN sampler: first-scan suppression and appeared/disappeared events.
// Run by developers and CI; depends on modules/devices, modules/domain and modules/platform.

package devices

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// fakeScanner returns one programmed scan per call.
type fakeScanner struct {
	scans []fakeScan
	calls int
}

type fakeScan struct {
	devices []domain.Device
	err     error
}

func (f *fakeScanner) Scan(_ context.Context, _ string) ([]domain.Device, error) {
	scan := f.scans[min(f.calls, len(f.scans)-1)]
	f.calls++
	if scan.err != nil {
		return nil, scan.err
	}
	return slices.Clone(scan.devices), nil
}

// testClock is a manually advanced clock starting in the past, so that
// domain.NewEvent accepts its timestamps.
type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time          { return c.now }
func (c *testClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newTestClock() *testClock {
	return &testClock{now: time.Now().UTC().Add(-time.Hour).Truncate(time.Second)}
}

func findMetric(metrics []domain.Metric, name, mac string) *domain.Metric {
	for i := range metrics {
		if metrics[i].Metric == name && (mac == "" || metrics[i].Labels.Get("mac") == mac) {
			return &metrics[i]
		}
	}
	return nil
}

func TestFirstScanSuppressesEvents(t *testing.T) {
	clock := newTestClock()
	scanner := &fakeScanner{scans: []fakeScan{{devices: []domain.Device{devA}}}}
	s := NewSampler(scanner, WithClock(clock.Now))

	metrics, events, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("first scan events = %d, want 0", len(events))
	}
	present := findMetric(metrics, "device_present", devA.MAC)
	if present == nil || present.Value != 1 || present.Source != "lan" {
		t.Fatalf("device_present = %+v, want value 1 from lan", present)
	}
	count := findMetric(metrics, "device_count", "")
	if count == nil || count.Value != 1 || count.Labels.Get("iface") != "all" {
		t.Fatalf("device_count = %+v, want value 1 iface=all", count)
	}
}

func TestAppearedAndDisappearedEvents(t *testing.T) {
	clock := newTestClock()
	scanner := &fakeScanner{scans: []fakeScan{
		{devices: []domain.Device{devA}},
		{devices: []domain.Device{devA, devB}},
		{devices: []domain.Device{devB}},
	}}
	s := NewSampler(scanner, WithClock(clock.Now))
	ctx := context.Background()

	if _, _, err := s.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	metrics, events, err := s.Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != "device_appeared" {
		t.Fatalf("events = %+v, want one device_appeared", events)
	}
	if events[0].Labels.Get("mac") != devB.MAC || events[0].Payload["ip"] != devB.IP {
		t.Errorf("appeared event = %+v payload %+v", events[0].Labels, events[0].Payload)
	}
	if m := findMetric(metrics, "device_present", devB.MAC); m == nil || m.Value != 1 {
		t.Errorf("device_present B = %+v, want 1", m)
	}

	clock.Advance(time.Minute)
	metrics, events, err = s.Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != "device_disappeared" {
		t.Fatalf("events = %+v, want one device_disappeared", events)
	}
	if m := findMetric(metrics, "device_present", devA.MAC); m == nil || m.Value != 0 {
		t.Errorf("device_present A = %+v, want 0 after disappearing", m)
	}
}

func TestNoChangeNoEventsAndVendorOptIn(t *testing.T) {
	clock := newTestClock()
	withVendor := devA
	withVendor.Vendor = "ACME"
	scanner := &fakeScanner{scans: []fakeScan{{devices: []domain.Device{withVendor}}}}
	s := NewSampler(scanner, WithClock(clock.Now)) // resolveVendors off by default

	metrics, _, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m := findMetric(metrics, "device_present", devA.MAC); m == nil || m.Labels.Get("vendor") != "" {
		t.Errorf("vendor = %+v, want cleared without opt-in", m)
	}

	clock.Advance(time.Minute)
	_, events, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("unchanged scan events = %+v, want none", events)
	}
}

func TestScannerErrorKeepsState(t *testing.T) {
	clock := newTestClock()
	boom := errors.New("boom")
	scanner := &fakeScanner{scans: []fakeScan{
		{devices: []domain.Device{devA}},
		{err: boom},
		{devices: []domain.Device{devA, devB}},
	}}
	s := NewSampler(scanner, WithClock(clock.Now))
	ctx := context.Background()

	if _, _, err := s.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	metrics, events, err := s.Sample(ctx)
	if !errors.Is(err, boom) || metrics != nil || events != nil {
		t.Fatalf("err=%v metrics=%v events=%v, want boom,nil,nil", err, metrics, events)
	}
	clock.Advance(time.Minute)
	_, events, err = s.Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != "device_appeared" {
		t.Errorf("after error events = %+v, want B to appear against the kept state", events)
	}
}
