// modules/dashboard/dashboard_test.go
// Tests against a seeded embedded SQLite store, reopened read-only.
// Depends on modules/store (writer for seeding) and modules/domain.
package dashboard

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// testNow anchors every seed in the past so domain validation accepts it.
func testNow() time.Time {
	return time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
}

// newTestLoader seeds a small store and returns a loader over it, read-only.
func newTestLoader(t *testing.T) *Loader {
	t.Helper()
	now := testNow()
	path := filepath.Join(t.TempDir(), "sentinel.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	w, err := st.Writer()
	if err != nil {
		t.Fatalf("writer: %v", err)
	}
	ctx := context.Background()
	dayStart := domain.DayStart(now)
	m := func(ts time.Time, source, name string, labels domain.Labels, v float64) domain.Metric {
		return domain.Metric{Timestamp: ts, Source: source, Metric: name, Labels: labels, Value: v}
	}
	eth0 := domain.Labels{"iface": "eth0"}
	ms := []domain.Metric{
		m(now.Add(-15*time.Second), "iface", "rx_rate", eth0, 500),
		m(now.Add(-15*time.Second), "iface", "tx_rate", eth0, 250),
		m(now.Add(-5*time.Second), "iface", "rx_rate", eth0, 1000),
		m(now.Add(-5*time.Second), "iface", "tx_rate", eth0, 2000),
		m(dayStart.Add(time.Minute), "iface", "rx_bytes", eth0, 1000),
		m(now.Add(-5*time.Second), "iface", "rx_bytes", eth0, 3000),
		m(now.Add(-10*time.Second), "ping", "ok", domain.Labels{"target": "1.1.1.1"}, 1),
		m(now.Add(-40*time.Second), "ping", "rtt_ms", domain.Labels{"target": "1.1.1.1"}, 20),
		m(now.Add(-10*time.Second), "ping", "rtt_ms", domain.Labels{"target": "1.1.1.1"}, 12.5),
		m(now.Add(-20*time.Second), "lan", "device_present", domain.Labels{
			"mac": "aa:bb:cc:dd:ee:ff", "ip": "192.168.1.10", "iface": "eth0", "hostname": "host-a",
			"model": "Archer C6",
		}, 1),
		m(now.Add(-30*time.Second), "geo", "geo_info", domain.Labels{
			"ip": "203.0.113.5", "city": "Mountain View", "country": "United States", "asn": "AS15169",
		}, 1),
	}
	if _, err := w.WriteMetrics(ctx, ms); err != nil {
		t.Fatalf("write metrics: %v", err)
	}
	ev, err := domain.NewEvent("internet_down", domain.SeverityCritical,
		now.Add(-10*time.Minute), domain.Labels{"target": "1.1.1.1"}, nil)
	if err != nil {
		t.Fatalf("new event: %v", err)
	}
	if _, err := w.WriteEvent(ctx, ev); err != nil {
		t.Fatalf("write event: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	ro, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatalf("open read-only: %v", err)
	}
	t.Cleanup(func() { _ = ro.Close() })
	loader, err := NewLoader(LoaderOptions{
		Reader:    ro.Reader(),
		StorePath: path,
		Clock:     func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new loader: %v", err)
	}
	return loader
}

func TestNewLoaderRequiresReader(t *testing.T) {
	if _, err := NewLoader(LoaderOptions{}); err == nil {
		t.Fatal("NewLoader without Reader: error = nil, want an error")
	}
}

func TestLoadSnapshot(t *testing.T) {
	loader := newTestLoader(t)

	snap, err := loader.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if snap.Stale {
		t.Error("Stale = true, want false (newest sample 5s before the fixed clock)")
	}
	if snap.LastMetricAt == nil {
		t.Fatal("LastMetricAt = nil, want the newest sample")
	}
	if len(snap.Interfaces) != 1 || snap.Interfaces[0].Iface != "eth0" ||
		snap.Interfaces[0].RxRate != 1000 || snap.Interfaces[0].TxRate != 2000 {
		t.Errorf("Interfaces = %+v, want one eth0 row 1000/2000", snap.Interfaces)
	}
	if len(snap.Ping) != 1 || snap.Ping[0].Target != "1.1.1.1" || !snap.Ping[0].OK ||
		snap.Ping[0].RTTMS != 12.5 {
		t.Errorf("Ping = %+v, want one up 1.1.1.1 row at 12.5ms", snap.Ping)
	}
	if len(snap.Devices) != 1 || snap.Devices[0].MAC != "aa:bb:cc:dd:ee:ff" ||
		snap.Devices[0].Hostname != "host-a" || snap.Devices[0].Model != "Archer C6" {
		t.Errorf("Devices = %+v, want host-a and model Archer C6", snap.Devices)
	}
	if snap.Usage.DayRxBytes != 2000 {
		t.Errorf("DayRxBytes = %d, want 2000 (3000-1000)", snap.Usage.DayRxBytes)
	}
	if snap.EventsOpen != 1 || snap.Events24h != 1 || len(snap.Events) != 1 ||
		snap.Events[0].Type != "internet_down" || !snap.Events[0].Open {
		t.Errorf("Events = %+v open=%d 24h=%d, want one open internet_down", snap.Events, snap.EventsOpen, snap.Events24h)
	}
	if !strings.Contains(snap.Geo, "Mountain View") {
		t.Errorf("Geo = %q, want it to mention Mountain View", snap.Geo)
	}
	if snap.PublicIP != "203.0.113.5" {
		t.Errorf("PublicIP = %q, want 203.0.113.5", snap.PublicIP)
	}
	if len(snap.Traffic) != 2 || snap.Traffic[0].RxRate != 500 || snap.Traffic[0].TxRate != 250 ||
		snap.Traffic[1].RxRate != 1000 || snap.Traffic[1].TxRate != 2000 {
		t.Errorf("Traffic = %+v, want two ascending points 500/250 and 1000/2000", snap.Traffic)
	}
	if len(snap.Latency) != 2 || snap.Latency[0].RTTMS != 20 || snap.Latency[1].RTTMS != 12.5 {
		t.Errorf("Latency = %+v, want two ascending points 20 and 12.5", snap.Latency)
	}
}

func TestLoaderUsageCache(t *testing.T) {
	loader := newTestLoader(t)
	baseNow := loader.clock()
	clockNow := baseNow
	loader.clock = func() time.Time { return clockNow }
	ctx := context.Background()

	first, err := loader.Load(ctx)
	if err != nil {
		t.Fatalf("first Load: %v", err)
	}
	if first.Usage.DayRxBytes != 2000 {
		t.Fatalf("first DayRxBytes = %d, want 2000", first.Usage.DayRxBytes)
	}

	// Insert a newer counter sample in a separate connection while the
	// read-only loader stays open (WAL allows both).
	add := func(value float64, at time.Time) {
		t.Helper()
		st, err := store.Open(loader.storePath)
		if err != nil {
			t.Fatalf("open writer: %v", err)
		}
		defer func() {
			if err := st.Close(); err != nil {
				t.Errorf("close writer: %v", err)
			}
		}()
		w, err := st.Writer()
		if err != nil {
			t.Fatalf("writer: %v", err)
		}
		m := domain.Metric{
			Timestamp: at.UTC(), Source: "iface", Metric: "rx_bytes",
			Labels: domain.Labels{"iface": "eth0"}, Value: value,
		}
		if _, err := w.WriteMetrics(ctx, []domain.Metric{m}); err != nil {
			t.Fatalf("write metric: %v", err)
		}
	}
	add(6000, baseNow.Add(-2*time.Second))

	// Within the TTL the cached 2000 is reused even though the store changed.
	cached, err := loader.Load(ctx)
	if err != nil {
		t.Fatalf("cached Load: %v", err)
	}
	if cached.Usage.DayRxBytes != 2000 {
		t.Errorf("cached DayRxBytes = %d, want 2000", cached.Usage.DayRxBytes)
	}
	clockNow = baseNow.Add(14 * time.Second)
	cached, err = loader.Load(ctx)
	if err != nil {
		t.Fatalf("14s Load: %v", err)
	}
	if cached.Usage.DayRxBytes != 2000 {
		t.Errorf("14s DayRxBytes = %d, want cached 2000", cached.Usage.DayRxBytes)
	}

	// At the TTL boundary the summary is recomputed: 1000 -> 3000 -> 6000.
	clockNow = baseNow.Add(usageCacheTTL)
	expired, err := loader.Load(ctx)
	if err != nil {
		t.Fatalf("expired Load: %v", err)
	}
	if expired.Usage.DayRxBytes != 5000 {
		t.Errorf("expired DayRxBytes = %d, want 5000", expired.Usage.DayRxBytes)
	}

	add(7000, baseNow.Add(-time.Second))
	again, err := loader.Load(ctx)
	if err != nil {
		t.Fatalf("cached2 Load: %v", err)
	}
	if again.Usage.DayRxBytes != 5000 {
		t.Errorf("cached2 DayRxBytes = %d, want cached 5000", again.Usage.DayRxBytes)
	}
	loader.InvalidateUsage()
	invalidated, err := loader.Load(ctx)
	if err != nil {
		t.Fatalf("invalidated Load: %v", err)
	}
	if invalidated.Usage.DayRxBytes != 6000 {
		t.Errorf("invalidated DayRxBytes = %d, want 6000", invalidated.Usage.DayRxBytes)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		n    uint64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{3000, "2.9 KiB"},
		{1024 * 1024, "1.0 MiB"},
		{5 << 30, "5.0 GiB"},
	}
	for _, c := range cases {
		if got := FormatBytes(c.n); got != c.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestFormatRate(t *testing.T) {
	cases := []struct {
		v    float64
		want string
	}{
		{0, "0 B/s"},
		{-10, "0 B/s"},
		{512.4, "512 B/s"},
		{1536, "1.5 KiB/s"},
		{2 << 20, "2.0 MiB/s"},
	}
	for _, c := range cases {
		if got := FormatRate(c.v); got != c.want {
			t.Errorf("FormatRate(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}
