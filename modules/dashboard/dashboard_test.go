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
		m(now.Add(-5*time.Second), "iface", "rx_rate", eth0, 1000),
		m(now.Add(-5*time.Second), "iface", "tx_rate", eth0, 2000),
		m(dayStart.Add(time.Minute), "iface", "rx_bytes", eth0, 1000),
		m(now.Add(-5*time.Second), "iface", "rx_bytes", eth0, 3000),
		m(now.Add(-10*time.Second), "ping", "ok", domain.Labels{"target": "1.1.1.1"}, 1),
		m(now.Add(-10*time.Second), "ping", "rtt_ms", domain.Labels{"target": "1.1.1.1"}, 12.5),
		m(now.Add(-20*time.Second), "lan", "device_present", domain.Labels{
			"mac": "aa:bb:cc:dd:ee:ff", "ip": "192.168.1.10", "iface": "eth0", "hostname": "host-a",
		}, 1),
		m(now.Add(-30*time.Second), "geo", "geo_info", domain.Labels{
			"city": "Mountain View", "country": "United States", "asn": "AS15169",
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
		snap.Devices[0].Hostname != "host-a" {
		t.Errorf("Devices = %+v, want host-a", snap.Devices)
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
