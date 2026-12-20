// modules/cmd/sentinel/usage_test.go
// Tests for "sentinel usage": totals, --period, --iface, output formats and the no-data exit code.
// Used by go test only; depends on the fixtures of common_test.go.

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// skipNearMidnight skips a test whose samples must fall in the current UTC day:
// they are placed a few hundred milliseconds before now.
func skipNearMidnight(t *testing.T) {
	t.Helper()
	if time.Since(domain.DayStart(time.Now().UTC())) < 5*time.Second {
		t.Skip("too close to UTC midnight for samples of the current day")
	}
}

// seedUsage writes counters of today for eth0 (rx 100 -> 600 -> 900, tx 10 -> 25 -> 25)
// and wlan0 (rx 5 -> 8): eth0 rx 800, tx 15; wlan0 rx 3.
func (e testEnv) seedUsage(t *testing.T) {
	t.Helper()
	now := time.Now().UTC()
	e.seed(t, func(ctx context.Context, w *store.Writer) {
		m := func(ago time.Duration, name, iface string, v float64) domain.Metric {
			return domain.Metric{Timestamp: now.Add(-ago), Source: "iface", Metric: name, Labels: domain.Labels{"iface": iface}, Value: v}
		}
		batch := []domain.Metric{
			m(300*time.Millisecond, "rx_bytes", "eth0", 100),
			m(200*time.Millisecond, "rx_bytes", "eth0", 600),
			m(100*time.Millisecond, "rx_bytes", "eth0", 900),
			m(300*time.Millisecond, "tx_bytes", "eth0", 10),
			m(200*time.Millisecond, "tx_bytes", "eth0", 25),
			m(100*time.Millisecond, "tx_bytes", "eth0", 25),
			m(200*time.Millisecond, "rx_bytes", "wlan0", 5),
			m(100*time.Millisecond, "rx_bytes", "wlan0", 8),
		}
		if _, err := w.WriteMetrics(ctx, batch); err != nil {
			t.Fatalf("write metrics: %v", err)
		}
	})
}

func TestUsageDayJSON(t *testing.T) {
	skipNearMidnight(t)
	env := newTestEnv(t)
	env.seedUsage(t)

	code, out, errText := execCLI(t, env, "usage", "--period", "day", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	got := decodeJSON[usagePayload](t, out)
	if got.Period != "day" || got.TotalRx != 803 || got.TotalTx != 15 {
		t.Errorf("payload = %+v, want day with rx 803 and tx 15", got)
	}
	if got.Iface != "" {
		t.Errorf("iface = %q, want it omitted without --iface", got.Iface)
	}
	if !got.From.Equal(domain.DayStart(time.Now().UTC())) || got.To.Sub(got.From) != 24*time.Hour || got.From.Location() != time.UTC {
		t.Errorf("window [%v, %v) is not the current UTC day", got.From, got.To)
	}
	if len(got.Buckets) != 2 || got.Buckets[0].Iface != "eth0" || got.Buckets[1].Iface != "wlan0" {
		t.Fatalf("buckets = %+v, want [eth0 wlan0]", got.Buckets)
	}
	if b := got.Buckets[0]; b.RxBytes != 800 || b.TxBytes != 15 || b.Complete {
		t.Errorf("eth0 bucket = %+v, want rx 800, tx 15, not complete", b)
	}
	if b := got.Buckets[1]; b.RxBytes != 3 || b.TxBytes != 0 {
		t.Errorf("wlan0 bucket = %+v, want rx 3, tx 0", b)
	}
	if !strings.Contains(out, `"total_rx_bytes"`) || !strings.Contains(out, `"rx_bytes"`) {
		t.Errorf("JSON key names differ from the documented ones:\n%s", out)
	}
}

func TestUsageDefaultsToDay(t *testing.T) {
	skipNearMidnight(t)
	env := newTestEnv(t)
	env.seedUsage(t)
	code, out, _ := execCLI(t, env, "usage", "--format", "json")
	if got := decodeJSON[usagePayload](t, out); code != 0 || got.Period != "day" {
		t.Errorf("exit %d, period %q, want exit 0 and day", code, got.Period)
	}
}

func TestUsageMonth(t *testing.T) {
	skipNearMidnight(t)
	env := newTestEnv(t)
	env.seedUsage(t)
	code, out, errText := execCLI(t, env, "usage", "--period", "MONTH", "--format", "json") // case-insensitive
	if code != 0 {
		t.Fatalf("exit code = %d (stderr: %s)", code, errText)
	}
	got := decodeJSON[usagePayload](t, out)
	if got.Period != "month" || got.TotalRx != 803 || got.From.Day() != 1 {
		t.Errorf("payload = %+v, want the month from day 1 with rx 803", got)
	}
}

func TestUsageIfaceFilter(t *testing.T) {
	skipNearMidnight(t)
	env := newTestEnv(t)
	env.seedUsage(t)

	code, out, errText := execCLI(t, env, "usage", "--iface", "eth0", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d (stderr: %s)", code, errText)
	}
	got := decodeJSON[usagePayload](t, out)
	if got.Iface != "eth0" || len(got.Buckets) != 1 || got.Buckets[0].Iface != "eth0" || got.TotalRx != 800 {
		t.Errorf("payload = %+v, want eth0 only", got)
	}

	if code, _, errText := execCLI(t, env, "usage", "--iface", "nope0"); code != 2 || !strings.Contains(errText, "no usage data") {
		t.Errorf("unknown iface: exit %d, stderr %q, want exit 2", code, errText)
	}
}

func TestUsageInvalidPeriodIsExit1(t *testing.T) {
	env := newTestEnv(t) // no database: the flag must be rejected before the store is opened
	code, out, errText := execCLI(t, env, "usage", "--period", "bogus")
	if code != 1 || !strings.Contains(errText, `invalid --period "bogus"`) || out != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want exit 1 about --period", code, out, errText)
	}
}

func TestUsageEmptyStoreIsExit2(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, nil)
	code, out, errText := execCLI(t, env, "usage", "--format", "json")
	if code != 2 || out != "" || !strings.Contains(errText, "no usage data for the current day") {
		t.Errorf("exit %d, stdout %q, stderr %q, want exit 2 and a no-data message", code, out, errText)
	}
	if code, _, errText := execCLI(t, env, "usage", "--period", "month"); code != 2 || !strings.Contains(errText, "current month") {
		t.Errorf("month: exit %d, stderr %q", code, errText)
	}
}

func TestUsageMissingStoreIsExit2(t *testing.T) {
	env := newTestEnv(t)
	if code, _, errText := execCLI(t, env, "usage"); code != 2 || !strings.Contains(errText, "sentineld") {
		t.Errorf("exit %d, stderr %q, want exit 2 mentioning sentineld", code, errText)
	}
}

func TestUsageTableAndCSV(t *testing.T) {
	skipNearMidnight(t)
	env := newTestEnv(t)
	env.seedUsage(t)

	_, out, _ := execCLI(t, env, "usage", "--format", "table")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("table has %d lines, want a header and two rows:\n%s", len(lines), out)
	}
	for _, col := range []string{"START", "END", "IFACE", "RX", "TX", "COMPLETE"} {
		if !strings.Contains(lines[0], col) {
			t.Errorf("header %q lacks %q", lines[0], col)
		}
	}
	// Exact byte counts, not humanized.
	if f := strings.Fields(lines[1]); len(f) != 6 || f[2] != "eth0" || f[3] != "800" || f[4] != "15" || f[5] != "false" {
		t.Errorf("first row = %q, want eth0 800 15 false", lines[1])
	}

	_, out, _ = execCLI(t, env, "usage", "--format", "csv")
	if !strings.HasPrefix(out, "START,END,IFACE,RX,TX,COMPLETE\n") || !strings.Contains(out, ",eth0,800,15,false\n") {
		t.Errorf("csv = %q", out)
	}
}
