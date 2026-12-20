// modules/tui/data_test.go
// Loader tests against a seeded embedded SQLite store, reopened read-only.
// Depends on modules/store (writer for seeding), modules/domain and modules/usage.

package tui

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

func seedMetric(ts time.Time, source, name string, labels domain.Labels, value float64) domain.Metric {
	return domain.Metric{
		Timestamp: ts,
		Source:    source,
		Metric:    name,
		Labels:    labels,
		Value:     value,
	}
}

// seedStore writes the controlled dataset and returns the database path.
func seedStore(t *testing.T, now time.Time) string {
	t.Helper()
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

	ms := []domain.Metric{
		// Interface rates (newest overall sample is wlan0 rx at now-3s).
		seedMetric(now.Add(-5*time.Second), "iface", "rx_rate", domain.Labels{"iface": "eth0"}, 100),
		seedMetric(now.Add(-5*time.Second), "iface", "tx_rate", domain.Labels{"iface": "eth0"}, 50),
		seedMetric(now.Add(-3*time.Second), "iface", "rx_rate", domain.Labels{"iface": "wlan0"}, 10),
		seedMetric(now.Add(-3*time.Second), "iface", "tx_rate", domain.Labels{"iface": "wlan0"}, 20),
		// Cumulative counters for the Usage tab (today's delta: 2000/1000).
		seedMetric(dayStart.Add(time.Minute), "iface", "rx_bytes", domain.Labels{"iface": "eth0"}, 1000),
		seedMetric(dayStart.Add(time.Minute), "iface", "tx_bytes", domain.Labels{"iface": "eth0"}, 500),
		seedMetric(now.Add(-5*time.Second), "iface", "rx_bytes", domain.Labels{"iface": "eth0"}, 3000),
		seedMetric(now.Add(-5*time.Second), "iface", "tx_bytes", domain.Labels{"iface": "eth0"}, 1500),
		// Ping diagnostics for two targets.
		seedMetric(now.Add(-10*time.Second), "ping", "ok", domain.Labels{"target": "1.1.1.1"}, 1),
		seedMetric(now.Add(-10*time.Second), "ping", "rtt_ms", domain.Labels{"target": "1.1.1.1"}, 12),
		seedMetric(now.Add(-10*time.Second), "ping", "jitter_ms", domain.Labels{"target": "1.1.1.1"}, 2),
		seedMetric(now.Add(-10*time.Second), "ping", "loss_percent", domain.Labels{"target": "1.1.1.1"}, 0),
		seedMetric(now.Add(-8*time.Second), "ping", "ok", domain.Labels{"target": "8.8.8.8"}, 0),
		seedMetric(now.Add(-8*time.Second), "ping", "rtt_ms", domain.Labels{"target": "8.8.8.8"}, 0),
		seedMetric(now.Add(-8*time.Second), "ping", "jitter_ms", domain.Labels{"target": "8.8.8.8"}, 0),
		seedMetric(now.Add(-8*time.Second), "ping", "loss_percent", domain.Labels{"target": "8.8.8.8"}, 100),
		// One device present, one whose newest sample says gone.
		seedMetric(now.Add(-20*time.Second), "lan", "device_present", domain.Labels{
			"mac": "aa:bb:cc:dd:ee:ff", "ip": "192.168.1.10", "iface": "eth0",
			"hostname": "host-a", "vendor": "Vendor A",
		}, 1),
		seedMetric(now.Add(-15*time.Second), "lan", "device_present", domain.Labels{
			"mac": "aa:bb:cc:dd:ee:02", "ip": "192.168.1.12", "iface": "eth0",
		}, 0),
		// Geo line for the Summary tab.
		seedMetric(now.Add(-30*time.Second), "geo", "geo_info", domain.Labels{
			"ip": "203.0.113.7", "country": "United States", "country_code": "US",
			"city": "Mountain View", "region": "California", "asn": "AS15169", "org": "Google LLC",
		}, 1),
	}
	if _, err := w.WriteMetrics(ctx, ms); err != nil {
		t.Fatalf("write metrics: %v", err)
	}

	openEv, err := domain.NewEvent("device_appeared", domain.SeverityWarning,
		now.Add(-2*time.Hour), domain.Labels{"mac": "aa:bb:cc:dd:ee:ff"}, nil)
	if err != nil {
		t.Fatalf("new open event: %v", err)
	}
	if _, err := w.WriteEvent(ctx, openEv); err != nil {
		t.Fatalf("write open event: %v", err)
	}

	closedEv, err := domain.NewEvent("internet_down", domain.SeverityCritical,
		now.Add(-time.Hour), nil, nil)
	if err != nil {
		t.Fatalf("new closed event: %v", err)
	}
	closedID, err := w.WriteEvent(ctx, closedEv)
	if err != nil {
		t.Fatalf("write closed event: %v", err)
	}
	if err := w.CloseEvent(ctx, closedID, now.Add(-30*time.Minute)); err != nil {
		t.Fatalf("close event: %v", err)
	}

	oldEv, err := domain.NewEvent("device_disappeared", domain.SeverityInfo,
		now.Add(-48*time.Hour), nil, nil)
	if err != nil {
		t.Fatalf("new old event: %v", err)
	}
	oldID, err := w.WriteEvent(ctx, oldEv)
	if err != nil {
		t.Fatalf("write old event: %v", err)
	}
	if err := w.CloseEvent(ctx, oldID, now.Add(-47*time.Hour)); err != nil {
		t.Fatalf("close old event: %v", err)
	}

	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	return path
}

// emptyStorePath creates and closes an empty database.
func emptyStorePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "empty.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open empty store: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close empty store: %v", err)
	}
	return path
}

// openTestReader reopens path read-only and registers cleanup.
func openTestReader(t *testing.T, path string) *store.Store {
	t.Helper()
	st, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatalf("open read-only: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestLoadSummary(t *testing.T) {
	now := testNow()
	r := openTestReader(t, seedStore(t, now)).Reader()
	ctx := context.Background()

	d := loadSummary(ctx, r, now, 30*time.Second)
	if d.Err != nil {
		t.Fatalf("Err = %v", d.Err)
	}
	if want := now.Add(-3 * time.Second); !d.LastMetricAt.Equal(want) {
		t.Errorf("LastMetricAt = %v, want %v", d.LastMetricAt, want)
	}
	if d.Stale {
		t.Error("Stale = true, want false (age 3s < 30s)")
	}
	if d.IfaceCount != 2 {
		t.Errorf("IfaceCount = %d, want 2", d.IfaceCount)
	}
	if d.Events24h != 2 {
		t.Errorf("Events24h = %d, want 2", d.Events24h)
	}
	if d.EventsOpen != 1 {
		t.Errorf("EventsOpen = %d, want 1", d.EventsOpen)
	}
	for _, want := range []string{"Mountain View", "United States", "AS15169"} {
		if !strings.Contains(d.GeoLine, want) {
			t.Errorf("GeoLine = %q, want substring %q", d.GeoLine, want)
		}
	}

	stale := loadSummary(ctx, r, now.Add(2*time.Hour), 30*time.Second)
	if !stale.Stale {
		t.Error("Stale = false for a 2h old sample, want true")
	}
}

func TestLoadNetwork(t *testing.T) {
	now := testNow()
	r := openTestReader(t, seedStore(t, now)).Reader()

	d := loadNetwork(context.Background(), r, now)
	if d.Err != nil {
		t.Fatalf("Err = %v", d.Err)
	}
	if len(d.Rows) != 2 {
		t.Fatalf("len(Rows) = %d, want 2 (%v)", len(d.Rows), d.Rows)
	}
	if d.Rows[0].Iface != "eth0" || d.Rows[1].Iface != "wlan0" {
		t.Errorf("rows not sorted by iface: %v", d.Rows)
	}
	if d.Rows[0].RxRate != 100 || d.Rows[0].TxRate != 50 {
		t.Errorf("eth0 rates = %v/%v, want 100/50", d.Rows[0].RxRate, d.Rows[0].TxRate)
	}
	if want := now.Add(-5 * time.Second); !d.Rows[0].At.Equal(want) {
		t.Errorf("eth0 At = %v, want %v", d.Rows[0].At, want)
	}
}

func TestLoadDiagnostics(t *testing.T) {
	now := testNow()
	r := openTestReader(t, seedStore(t, now)).Reader()

	d := loadDiagnostics(context.Background(), r, now)
	if d.Err != nil {
		t.Fatalf("Err = %v", d.Err)
	}
	if len(d.Rows) != 2 {
		t.Fatalf("len(Rows) = %d, want 2 (%v)", len(d.Rows), d.Rows)
	}
	if d.Rows[0].Target != "1.1.1.1" || !d.Rows[0].OK || d.Rows[0].RTTMs != 12 ||
		d.Rows[0].JitterMs != 2 || d.Rows[0].LossPct != 0 {
		t.Errorf("first row = %+v, want 1.1.1.1 ok 12/2/0", d.Rows[0])
	}
	if d.Rows[1].Target != "8.8.8.8" || d.Rows[1].OK || d.Rows[1].LossPct != 100 {
		t.Errorf("second row = %+v, want 8.8.8.8 not ok loss 100", d.Rows[1])
	}
}

func TestLoadDevices(t *testing.T) {
	now := testNow()
	r := openTestReader(t, seedStore(t, now)).Reader()

	d := loadDevices(context.Background(), r, now)
	if d.Err != nil {
		t.Fatalf("Err = %v", d.Err)
	}
	if len(d.Rows) != 1 {
		t.Fatalf("len(Rows) = %d, want 1 (%v)", len(d.Rows), d.Rows)
	}
	row := d.Rows[0]
	if row.MAC != "aa:bb:cc:dd:ee:ff" || row.IP != "192.168.1.10" || row.Iface != "eth0" ||
		row.Hostname != "host-a" || row.Vendor != "Vendor A" {
		t.Errorf("row = %+v", row)
	}
	if want := now.Add(-20 * time.Second); !row.LastSeen.Equal(want) {
		t.Errorf("LastSeen = %v, want %v", row.LastSeen, want)
	}
}

func TestLoadUsage(t *testing.T) {
	now := testNow()
	r := openTestReader(t, seedStore(t, now)).Reader()

	d := loadUsage(context.Background(), r, now)
	if d.Err != nil {
		t.Fatalf("Err = %v", d.Err)
	}
	if d.Day.TotalRx != 2000 || d.Day.TotalTx != 1000 {
		t.Errorf("Day totals = %d/%d, want 2000/1000", d.Day.TotalRx, d.Day.TotalTx)
	}
	if d.Month.TotalRx != 2000 || d.Month.TotalTx != 1000 {
		t.Errorf("Month totals = %d/%d, want 2000/1000", d.Month.TotalRx, d.Month.TotalTx)
	}
	if len(d.Day.Buckets) != 1 {
		t.Errorf("Day buckets = %d, want 1", len(d.Day.Buckets))
	}
	if d.Projection.SpentRx != 2000 || d.Projection.ProjRx == 0 {
		t.Errorf("Projection = %+v, want spent 2000 and proj > 0", d.Projection)
	}
}

func TestLoadAlerts(t *testing.T) {
	now := testNow()
	r := openTestReader(t, seedStore(t, now)).Reader()

	d := loadAlerts(context.Background(), r, now, 24*time.Hour)
	if d.Err != nil {
		t.Fatalf("Err = %v", d.Err)
	}
	if len(d.Open) != 1 || d.Open[0].Type != "device_appeared" {
		t.Fatalf("Open = %v, want one device_appeared", d.Open)
	}
	if d.Open[0].EndedAt != nil {
		t.Errorf("open row EndedAt = %v, want nil", d.Open[0].EndedAt)
	}
	if len(d.Recent) != 2 {
		t.Fatalf("len(Recent) = %d, want 2 (%v)", len(d.Recent), d.Recent)
	}
	// Newest first: internet_down (now-1h) before device_appeared (now-2h).
	if d.Recent[0].Type != "internet_down" || d.Recent[1].Type != "device_appeared" {
		t.Errorf("Recent order = %s, %s", d.Recent[0].Type, d.Recent[1].Type)
	}
	if d.Recent[0].EndedAt == nil {
		t.Error("closed row EndedAt = nil, want set")
	}
	if d.Recent[0].Duration == "" {
		t.Error("Duration empty, want a formatted duration")
	}
}

func TestLoadersEmptyStore(t *testing.T) {
	now := testNow()
	r := openTestReader(t, emptyStorePath(t)).Reader()
	ctx := context.Background()

	if d := loadSummary(ctx, r, now, 30*time.Second); d.Err != nil ||
		!d.LastMetricAt.IsZero() || !d.Stale || d.IfaceCount != 0 || d.GeoLine != "" {
		t.Errorf("empty summary = %+v (Err %v)", d, d.Err)
	}
	if d := loadNetwork(ctx, r, now); d.Err != nil || len(d.Rows) != 0 {
		t.Errorf("empty network = %+v (Err %v)", d, d.Err)
	}
	if d := loadDiagnostics(ctx, r, now); d.Err != nil || len(d.Rows) != 0 {
		t.Errorf("empty diagnostics = %+v (Err %v)", d, d.Err)
	}
	if d := loadDevices(ctx, r, now); d.Err != nil || len(d.Rows) != 0 {
		t.Errorf("empty devices = %+v (Err %v)", d, d.Err)
	}
	if d := loadUsage(ctx, r, now); d.Err != nil || len(d.Day.Buckets) != 0 ||
		len(d.Month.Buckets) != 0 {
		t.Errorf("empty usage = day %d month %d buckets (Err %v)",
			len(d.Day.Buckets), len(d.Month.Buckets), d.Err)
	}
	if d := loadAlerts(ctx, r, now, 24*time.Hour); d.Err != nil ||
		len(d.Open) != 0 || len(d.Recent) != 0 {
		t.Errorf("empty alerts = %+v (Err %v)", d, d.Err)
	}
}
