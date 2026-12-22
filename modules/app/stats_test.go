// modules/app/stats_test.go
// Tests for the Statistics page helpers: window math, export naming and atomic CSV/JSON files.
// Used by go test only; depends on modules/stats, modules/store, modules/domain and the standard library.

package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/stats"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

func TestStatsWindow(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 34, 56, 0, time.UTC)
	cases := []struct {
		preset int
		count  int
		from   time.Time
		to     time.Time
	}{
		{0, 60, time.Date(2026, 3, 15, 11, 35, 0, 0, time.UTC),
			time.Date(2026, 3, 15, 12, 35, 0, 0, time.UTC)},
		{1, 24, time.Date(2026, 3, 14, 13, 0, 0, 0, time.UTC),
			time.Date(2026, 3, 15, 13, 0, 0, 0, time.UTC)},
		{2, 7, time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 3, 16, 0, 0, 0, 0, time.UTC)},
		{3, 30, time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 3, 16, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		p := statsPresets[tc.preset]
		from, to := statsWindow(p, now)
		if !from.Equal(tc.from) || !to.Equal(tc.to) {
			t.Errorf("preset %d window = %s..%s, want %s..%s",
				tc.preset, from, to, tc.from, tc.to)
		}
		if got := int(to.Sub(from) / p.granularity.Duration()); got != tc.count {
			t.Errorf("preset %d has %d buckets, want %d", tc.preset, got, tc.count)
		}
		req := statsRequest(p, now)
		if req.Granularity != p.granularity || !req.From.Equal(tc.from) ||
			!req.To.Equal(tc.to) || !req.Now.Equal(now) {
			t.Errorf("preset %d request = %+v", tc.preset, req)
		}
	}

	// A non-UTC clock still aligns the window to UTC buckets.
	zone := time.FixedZone("UTC+2", 2*60*60)
	from, to := statsWindow(statsPresets[1], now.In(zone))
	if !from.Equal(cases[1].from) || !to.Equal(cases[1].to) {
		t.Errorf("zoned window = %s..%s, want UTC-aligned", from, to)
	}
}

func TestStatsExportHelpers(t *testing.T) {
	if got := defaultStatsExportDir(""); got != "exports" {
		t.Errorf("defaultStatsExportDir(\"\") = %q, want exports", got)
	}
	if got, want := defaultStatsExportDir("/data/app"), filepath.Join("/data/app", "exports"); got != want {
		t.Errorf("defaultStatsExportDir = %q, want %q", got, want)
	}
	snap := stats.Snapshot{
		Granularity: stats.Hour,
		GeneratedAt: time.Date(2026, 3, 15, 12, 34, 56, 0, time.UTC),
	}
	if got, want := statsExportName(snap, "csv"), "stats-hour-20260315-123456.csv"; got != want {
		t.Errorf("statsExportName csv = %q, want %q", got, want)
	}
	if got, want := statsExportName(snap, "json"), "stats-hour-20260315-123456.json"; got != want {
		t.Errorf("statsExportName json = %q, want %q", got, want)
	}
}

func fixtureStatsSnapshot(t *testing.T) stats.Snapshot {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "telemetry.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	w, err := st.Writer()
	if err != nil {
		t.Fatalf("Writer: %v", err)
	}
	ctx := context.Background()
	base := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	labels := func(k, v string) domain.Labels { return domain.Labels{k: v} }
	batch := []domain.Metric{
		{Timestamp: at(0), Source: "iface", Metric: "rx_bytes", Labels: labels("iface", "eth0"), Value: 100},
		{Timestamp: at(10), Source: "iface", Metric: "rx_bytes", Labels: labels("iface", "eth0"), Value: 250},
		{Timestamp: at(0), Source: "iface", Metric: "tx_bytes", Labels: labels("iface", "eth0"), Value: 50},
		{Timestamp: at(10), Source: "iface", Metric: "tx_bytes", Labels: labels("iface", "eth0"), Value: 70},
		{Timestamp: at(5), Source: "iface", Metric: "rx_rate", Labels: labels("iface", "eth0"), Value: 1200},
		{Timestamp: at(5), Source: "iface", Metric: "tx_rate", Labels: labels("iface", "eth0"), Value: 300},
		{Timestamp: at(5), Source: "ping", Metric: "ok", Labels: labels("target", "1.1.1.1"), Value: 1},
		{Timestamp: at(5), Source: "ping", Metric: "rtt_ms", Labels: labels("target", "1.1.1.1"), Value: 12.5},
		{Timestamp: at(5), Source: "dns", Metric: "ok", Labels: labels("host", "example.com"), Value: 1},
		{Timestamp: at(5), Source: "dns", Metric: "duration_ms", Labels: labels("host", "example.com"), Value: 4.5},
	}
	if _, err := w.WriteMetrics(ctx, batch); err != nil {
		t.Fatalf("WriteMetrics: %v", err)
	}
	if _, err := w.WriteEvent(ctx, domain.Event{
		Type: "device_appeared", Severity: domain.SeverityInfo, StartedAt: at(5),
	}); err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}
	snap, err := stats.Compute(ctx, st.Reader(), stats.Request{
		Granularity: stats.Minute, From: base, To: base.Add(2 * time.Minute),
		Now: base.Add(90 * time.Second),
	})
	if err != nil {
		t.Fatalf("stats.Compute: %v", err)
	}
	return snap
}

func TestSaveStatsFile(t *testing.T) {
	snap := fixtureStatsSnapshot(t)
	dir := t.TempDir()

	csvPath := filepath.Join(dir, "nested", "stats.csv")
	if err := saveStatsFile(csvPath, snap, "csv"); err != nil {
		t.Fatalf("saveStatsFile csv: %v", err)
	}
	raw, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("csv rows = %d, want 3", len(rows))
	}
	if rows[0][0] != "bucket_start" || rows[0][22] != "events" {
		t.Errorf("csv header = %v", rows[0])
	}
	if rows[1][0] != "2026-03-15T12:00:00Z" || rows[1][2] != "true" ||
		rows[1][3] != "150" || rows[1][4] != "20" || rows[1][22] != "1" {
		t.Errorf("csv first bucket = %v", rows[1])
	}
	if rows[2][2] != "false" || rows[2][3] != "0" {
		t.Errorf("csv second bucket = %v", rows[2])
	}

	jsonPath := filepath.Join(dir, "stats.json")
	if err := saveStatsFile(jsonPath, snap, "json"); err != nil {
		t.Fatalf("saveStatsFile json: %v", err)
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json: %v", err)
	}
	var decoded stats.Snapshot
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if decoded.TotalRxBytes != 150 || decoded.TotalTxBytes != 20 ||
		len(decoded.Buckets) != 2 || len(decoded.Protocols) != 2 ||
		len(decoded.Destinations) != 2 || len(decoded.Events) != 1 {
		t.Errorf("decoded snapshot = %+v", decoded)
	}
	if decoded.Peaks.BusiestBucket == nil || decoded.Peaks.BusiestBucket.Value != 170 {
		t.Errorf("decoded peak = %+v", decoded.Peaks.BusiestBucket)
	}

	// Overwriting an existing export succeeds and leaves no temporary files.
	if err := saveStatsFile(csvPath, snap, "csv"); err != nil {
		t.Fatalf("overwrite csv: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(csvPath))
	if err != nil {
		t.Fatalf("read export dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".stats-") {
			t.Errorf("leftover temporary file %q", entry.Name())
		}
	}

	if err := saveStatsFile(filepath.Join(dir, "x.xml"), snap, "xml"); err == nil {
		t.Error("unknown format succeeded")
	}
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	if err := saveStatsFile(filepath.Join(blocker, "x.csv"), snap, "csv"); err == nil ||
		!strings.Contains(err.Error(), "create export folder") {
		t.Errorf("export under file = %v", err)
	}
}
