// modules/cmd/sentinel/stats_test.go
// Tests for "sentinel stats": JSON, CSV and table output, validation and the no-data exit code.
// Used by go test only; depends on the fixtures of common_test.go.

package main

import (
	"context"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/stats"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// skipNearMinute skips a test whose samples must all fall in the current UTC
// minute: they are placed a few hundred milliseconds before now.
func skipNearMinute(t *testing.T) {
	t.Helper()
	if time.Since(time.Now().UTC().Truncate(time.Minute)) < 5*time.Second {
		t.Skip("too close to a UTC minute boundary for samples of the current minute")
	}
}

// seedStats writes one minute of traffic, probes and an event around now:
// eth0 rx 100 -> 250 -> 400 (delta 300) and tx 50 -> 70 (delta 20),
// ping 1.1.1.1 ok at 12.5 ms, DNS example.com ok at 4.5 ms.
func (e testEnv) seedStats(t *testing.T) {
	t.Helper()
	now := time.Now().UTC()
	e.seed(t, func(ctx context.Context, w *store.Writer) {
		m := func(ago time.Duration, source, name string, labels domain.Labels, v float64) domain.Metric {
			return domain.Metric{Timestamp: now.Add(-ago), Source: source, Metric: name, Labels: labels, Value: v}
		}
		eth := domain.Labels{"iface": "eth0"}
		ping := domain.Labels{"target": "1.1.1.1"}
		host := domain.Labels{"host": "example.com", "resolver": "1.1.1.1"}
		batch := []domain.Metric{
			m(400*time.Millisecond, "iface", "rx_bytes", eth, 100),
			m(300*time.Millisecond, "iface", "rx_bytes", eth, 250),
			m(200*time.Millisecond, "iface", "rx_bytes", eth, 400),
			m(400*time.Millisecond, "iface", "tx_bytes", eth, 50),
			m(200*time.Millisecond, "iface", "tx_bytes", eth, 70),
			m(300*time.Millisecond, "iface", "rx_rate", eth, 1200),
			m(200*time.Millisecond, "iface", "tx_rate", eth, 300),
			m(300*time.Millisecond, "ping", "ok", ping, 1),
			m(300*time.Millisecond, "ping", "rtt_ms", ping, 12.5),
			m(300*time.Millisecond, "dns", "ok", host, 1),
			m(300*time.Millisecond, "dns", "duration_ms", host, 4.5),
		}
		if _, err := w.WriteMetrics(ctx, batch); err != nil {
			t.Fatalf("write metrics: %v", err)
		}
		if _, err := w.WriteEvent(ctx, domain.Event{
			Type: "device_appeared", Severity: domain.SeverityInfo,
			StartedAt: now.Add(-250 * time.Millisecond),
		}); err != nil {
			t.Fatalf("write event: %v", err)
		}
	})
}

func TestStatsMinuteJSON(t *testing.T) {
	skipNearMinute(t)
	env := newTestEnv(t)
	env.seedStats(t)

	code, out, errText := execCLI(t, env, "stats", "--granularity", "minute", "--window", "1h", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	snap := decodeJSON[stats.Snapshot](t, out)
	if snap.Granularity != stats.Minute || len(snap.Buckets) != 60 {
		t.Fatalf("granularity = %q, buckets = %d; want minute and 60", snap.Granularity, len(snap.Buckets))
	}
	if snap.TotalRxBytes != 300 || snap.TotalTxBytes != 20 || snap.TotalEvents != 1 {
		t.Errorf("totals = rx %d, tx %d, events %d; want 300, 20, 1",
			snap.TotalRxBytes, snap.TotalTxBytes, snap.TotalEvents)
	}
	last := snap.Buckets[len(snap.Buckets)-1]
	if last.RxBytes != 300 || last.TxBytes != 20 || last.Events != 1 || last.Complete {
		t.Errorf("current bucket = %+v, want rx 300, tx 20, 1 event, incomplete", last)
	}
	if last.RxRateMax != 1200 || last.TxRateMax != 300 {
		t.Errorf("current bucket rates = %+v", last)
	}
	if last.PingSamples != 1 || last.PingOK != 1 || last.PingAvgMS != 12.5 {
		t.Errorf("current bucket ping = %+v", last)
	}
	if last.DNSSamples != 1 || last.DNSOK != 1 || last.DNSAvgMS != 4.5 {
		t.Errorf("current bucket dns = %+v", last)
	}
	if len(snap.Interfaces) != 1 || snap.Interfaces[0].Name != "eth0" ||
		snap.Interfaces[0].RxBytes != 300 || snap.Interfaces[0].RxRateMax != 1200 {
		t.Errorf("interfaces = %+v", snap.Interfaces)
	}
	if len(snap.Destinations) != 2 ||
		snap.Destinations[0].Protocol != "ping" || snap.Destinations[0].Target != "1.1.1.1" ||
		snap.Destinations[0].Samples != 1 || snap.Destinations[0].AvgMS != 12.5 ||
		snap.Destinations[1].Protocol != "dns" || snap.Destinations[1].Target != "example.com" {
		t.Errorf("destinations = %+v", snap.Destinations)
	}
	if len(snap.Events) != 1 || snap.Events[0].Type != "device_appeared" ||
		snap.Events[0].Severity != "info" || snap.Events[0].Count != 1 {
		t.Errorf("events = %+v", snap.Events)
	}
	p := snap.Peaks
	if p.RxRate == nil || p.RxRate.Value != 1200 || p.RxRate.Subject != "eth0" {
		t.Errorf("rx peak = %+v", p.RxRate)
	}
	if p.PingRTT == nil || p.PingRTT.Value != 12.5 || p.PingRTT.Subject != "1.1.1.1" {
		t.Errorf("ping peak = %+v", p.PingRTT)
	}
	if p.DNSDuration == nil || p.DNSDuration.Value != 4.5 || p.DNSDuration.Subject != "example.com" {
		t.Errorf("dns peak = %+v", p.DNSDuration)
	}
	if p.BusiestBucket == nil || p.BusiestBucket.Value != 320 ||
		!p.BusiestBucket.Start.Equal(last.Start) {
		t.Errorf("busiest bucket = %+v, want current bucket with 320 bytes", p.BusiestBucket)
	}
}

func TestStatsCSV(t *testing.T) {
	skipNearMinute(t)
	env := newTestEnv(t)
	env.seedStats(t)

	code, out, errText := execCLI(t, env, "stats", "--granularity", "minute", "--window", "1h", "--format", "csv")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 61 {
		t.Fatalf("csv rows = %d, want 61 (header and 60 buckets)", len(rows))
	}
	if rows[0][0] != "bucket_start" || rows[0][2] != "complete" || rows[0][len(rows[0])-1] != "events" {
		t.Errorf("csv header = %v", rows[0])
	}
	last := rows[60]
	wantStart := time.Now().UTC().Truncate(time.Minute).Format(time.RFC3339)
	if last[0] != wantStart || last[2] != "false" || last[3] != "300" || last[4] != "20" ||
		last[5] != "1200.000" || last[22] != "1" {
		t.Errorf("last csv row = %v, want start %s, incomplete, rx 300, tx 20, rx max 1200, 1 event",
			last, wantStart)
	}
	if last[9] != "1" || last[10] != "1" || last[11] != "12.500" {
		t.Errorf("last csv ping columns = %v", last[9:14])
	}
	if last[14] != "1" || last[15] != "1" || last[16] != "4.500" {
		t.Errorf("last csv dns columns = %v", last[14:19])
	}
}

func TestStatsTable(t *testing.T) {
	skipNearMinute(t)
	env := newTestEnv(t)
	env.seedStats(t)

	code, out, errText := execCLI(t, env, "stats", "--granularity", "minute", "--window", "1h", "--format", "table")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 61 {
		t.Fatalf("table lines = %d, want 61", len(lines))
	}
	if !strings.Contains(lines[0], "START") || !strings.Contains(lines[0], "RX_MAX") ||
		!strings.Contains(lines[0], "EVENTS") {
		t.Errorf("table header = %q", lines[0])
	}
	if !strings.Contains(lines[60], "300") || !strings.Contains(lines[60], "1200.0") {
		t.Errorf("last table row = %q, want the current bucket values", lines[60])
	}
}

func TestStatsNoDataAndValidation(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, func(context.Context, *store.Writer) {})
	code, _, errText := execCLI(t, env, "stats", "--format", "json")
	if code != 2 {
		t.Errorf("empty store exit code = %d, want 2 (stderr: %s)", code, errText)
	}
	if !strings.Contains(errText, "no traffic, probes or events") {
		t.Errorf("stderr = %q, want a no-data message", errText)
	}

	empty := newTestEnv(t) // no database: invalid flags must fail before opening the store
	for _, args := range [][]string{
		{"stats", "--granularity", "week"},
		{"stats", "--window", "0s"},
		{"stats", "--granularity", "hour", "--window", "90m"},
	} {
		code, _, errText := execCLI(t, empty, append(args, "--format", "json")...)
		if code != 1 {
			t.Errorf("%v: exit code = %d, want 1 (stderr: %s)", args, code, errText)
		}
	}
}
