// modules/cmd/sentinel/status_test.go
// Tests for "sentinel status": JSON shape, table output, staleness and the empty-store exit code.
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

func TestStatusJSON(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	code, out, errText := execCLI(t, env, "status", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	got := decodeJSON[statusPayload](t, out)

	if got.LastMetricAt == nil || got.LastMetricAt.IsZero() {
		t.Error("last_metric_at is empty, want the time of the newest metric")
	}
	if got.LastMetricAt != nil && got.LastMetricAt.Location() != time.UTC {
		t.Errorf("last_metric_at is not UTC: %v", got.LastMetricAt.Location())
	}
	if got.DaemonStale {
		t.Errorf("daemon_stale = true (%s), want false for fresh data", got.DaemonStaleReason)
	}
	if got.LastEventAt == nil {
		t.Error("last_event_at is missing")
	}

	if len(got.Interfaces) != 2 || got.Interfaces[0].Iface != "eth0" || got.Interfaces[1].Iface != "wlan0" {
		t.Fatalf("interfaces = %+v, want [eth0 wlan0] sorted", got.Interfaces)
	}
	if e := got.Interfaces[0]; e.RxRate != 1000 || e.TxRate != 2000 {
		t.Errorf("eth0 = %+v, want the newest sample rx 1000 / tx 2000", e)
	}
	if w := got.Interfaces[1]; w.RxRate != 10 || w.TxRate != 20 {
		t.Errorf("wlan0 = %+v, want rx 10 / tx 20", w)
	}

	if len(got.Ping) != 2 || got.Ping[0].Target != "1.1.1.1" || got.Ping[1].Target != "8.8.8.8" {
		t.Fatalf("ping = %+v, want [1.1.1.1 8.8.8.8] sorted", got.Ping)
	}
	if p := got.Ping[0]; p.OK != 1 || p.RTTMS != 12.5 {
		t.Errorf("ping 1.1.1.1 = %+v, want ok 1 / 12.5 ms", p)
	}
	if p := got.Ping[1]; p.OK != 0 || p.RTTMS != 0 {
		t.Errorf("ping 8.8.8.8 = %+v, want ok 0 / unknown rtt 0", p)
	}

	if got.Events24h != 3 || got.EventsOpen != 2 {
		t.Errorf("events_24h = %d, events_open = %d, want 3 and 2", got.Events24h, got.EventsOpen)
	}
}

func TestStatusJSONHasStableKeys(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	_, out, _ := execCLI(t, env, "status", "--format", "json")
	raw := decodeJSON[map[string]any](t, out)
	for _, key := range []string{"now", "last_metric_at", "daemon_stale", "interfaces", "ping", "events_24h", "events_open"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("JSON has no %q key: %s", key, out)
		}
	}
}

func TestStatusTable(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	code, out, errText := execCLI(t, env, "status", "--format", "table")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 {
		t.Fatalf("table has %d lines, want a header and data rows:\n%s", len(lines), out)
	}
	for _, col := range []string{"INTERFACE", "RX", "TX"} {
		if !strings.Contains(lines[0], col) {
			t.Errorf("header %q lacks %q", lines[0], col)
		}
	}
	if f := strings.Fields(lines[1]); len(f) != 3 || f[0] != "eth0" || f[1] != "1000" || f[2] != "2000" {
		t.Errorf("first data row = %q, want eth0 1000 2000", lines[1])
	}
}

func TestStatusCSV(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	code, out, _ := execCLI(t, env, "status", "--format", "csv")
	if code != 0 || !strings.HasPrefix(out, "INTERFACE,RX,TX\neth0,1000,2000\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestStatusAutoFormatIsJSONInAPipe(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	_, out, _ := execCLI(t, env, "status") // buffers are not terminals
	decodeJSON[statusPayload](t, out)
}

func TestStatusEmptyStoreIsExit2(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, nil) // schema only, no rows

	code, out, errText := execCLI(t, env, "status", "--format", "json")
	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if !strings.Contains(errText, "sentineld") {
		t.Errorf("stderr = %q, want it to mention sentineld", errText)
	}
	if out != "" {
		t.Errorf("stdout = %q, want it empty on error", out)
	}
}

func TestStatusMissingStoreIsExit2(t *testing.T) {
	env := newTestEnv(t) // the database file does not exist
	code, _, errText := execCLI(t, env, "status")
	if code != 2 || !strings.Contains(errText, "sentineld") {
		t.Errorf("exit %d, stderr %q, want exit 2 and a mention of sentineld", code, errText)
	}
}

func TestStatusStaleDaemon(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, func(ctx context.Context, w *store.Writer) {
		old := domain.Metric{
			Timestamp: time.Now().UTC().Add(-time.Hour), Source: "iface", Metric: "rx_rate",
			Labels: domain.Labels{"iface": "eth0"}, Value: 5,
		}
		if err := w.WriteMetric(ctx, old); err != nil {
			t.Fatal(err)
		}
	})

	code, out, errText := execCLI(t, env, "status", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	got := decodeJSON[statusPayload](t, out)
	if !got.DaemonStale || got.DaemonStaleReason == "" {
		t.Errorf("daemon_stale = %v (%q), want true with a reason for a metric an hour old", got.DaemonStale, got.DaemonStaleReason)
	}

	// In table form the warning goes to stderr, so a pipe of stdout stays clean.
	code, _, errText = execCLI(t, env, "status", "--format", "table")
	if code != 0 || !strings.Contains(errText, "stale") {
		t.Errorf("exit %d, stderr %q, want a stale warning", code, errText)
	}
}

func TestStatusEventsOnlyIsNotNoData(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, func(ctx context.Context, w *store.Writer) {
		_, err := w.WriteEvent(ctx, domain.Event{Type: "internet_down", Severity: domain.SeverityError, StartedAt: time.Now().UTC().Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
	})
	code, out, errText := execCLI(t, env, "status", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	got := decodeJSON[statusPayload](t, out)
	if got.LastMetricAt != nil || got.Events24h != 1 || !got.DaemonStale {
		t.Errorf("payload = %+v, want no metrics, 1 recent event and a stale daemon", got)
	}
}

func TestStatusRejectsArguments(t *testing.T) {
	env := newTestEnv(t)
	if code, _, _ := execCLI(t, env, "status", "extra"); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
}
