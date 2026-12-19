// modules/cmd/sentinel/speed_test.go
// Tests for "sentinel speed": rows per interface, --iface, --window and the no-data exit code.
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

func TestSpeedJSON(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	code, out, errText := execCLI(t, env, "speed", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	got := decodeJSON[speedPayload](t, out)
	if got.Window != (5 * time.Minute).String() {
		t.Errorf("window = %q, want %q", got.Window, (5 * time.Minute).String())
	}
	if len(got.Rows) != 2 || got.Rows[0].Iface != "eth0" || got.Rows[1].Iface != "wlan0" {
		t.Fatalf("rows = %+v, want [eth0 wlan0] sorted", got.Rows)
	}
	if r := got.Rows[0]; r.RxRate != 1000 || r.TxRate != 2000 {
		t.Errorf("eth0 = %+v, want the newest sample rx 1000 / tx 2000", r)
	}
	for _, r := range got.Rows {
		if r.At.IsZero() || r.At.Location() != time.UTC || time.Since(r.At) > time.Minute {
			t.Errorf("row %s: at = %v, want a recent UTC time", r.Iface, r.At)
		}
	}
}

func TestSpeedIfaceFilter(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	code, out, errText := execCLI(t, env, "speed", "--iface", "eth0", "--format", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	got := decodeJSON[speedPayload](t, out)
	if len(got.Rows) != 1 || got.Rows[0].Iface != "eth0" {
		t.Errorf("rows = %+v, want only eth0", got.Rows)
	}

	code, _, errText = execCLI(t, env, "speed", "--iface", "nope0")
	if code != 2 || !strings.Contains(errText, "nope0") {
		t.Errorf("unknown iface: exit %d, stderr %q, want exit 2 naming the interface", code, errText)
	}
}

func TestSpeedTableAndCSV(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	_, out, _ := execCLI(t, env, "speed", "--format", "table")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "IFACE") || !strings.Contains(lines[0], "RX (B/s)") {
		t.Errorf("table = %q, want a header and two rows", out)
	}

	_, out, _ = execCLI(t, env, "speed", "--format", "csv")
	if !strings.HasPrefix(out, "IFACE,RX (B/s),TX (B/s),AT\neth0,1000,2000,") {
		t.Errorf("csv = %q", out)
	}
}

func TestSpeedNoDataInWindowIsExit2(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, func(ctx context.Context, w *store.Writer) {
		old := domain.Metric{
			Timestamp: time.Now().UTC().Add(-2 * time.Hour), Source: "iface", Metric: "rx_rate",
			Labels: domain.Labels{"iface": "eth0"}, Value: 1,
		}
		if err := w.WriteMetric(ctx, old); err != nil {
			t.Fatal(err)
		}
	})

	code, out, errText := execCLI(t, env, "speed", "--format", "json")
	if code != 2 || out != "" || !strings.Contains(errText, "no speed data in last 5m0s") {
		t.Errorf("exit %d, stdout %q, stderr %q, want exit 2 and a no-data message", code, out, errText)
	}

	// A wider window finds the old sample.
	code, out, errText = execCLI(t, env, "speed", "--window", "3h", "--format", "json")
	if code != 0 {
		t.Fatalf("--window 3h: exit %d, stderr %s", code, errText)
	}
	if got := decodeJSON[speedPayload](t, out); len(got.Rows) != 1 || got.Rows[0].RxRate != 1 {
		t.Errorf("rows = %+v, want the two-hour-old sample", got.Rows)
	}
}

func TestSpeedInvalidWindow(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	for _, w := range []string{"0s", "-5m"} {
		if code, _, errText := execCLI(t, env, "speed", "--window", w); code != 1 || !strings.Contains(errText, "--window") {
			t.Errorf("--window %s: exit %d, stderr %q, want exit 1 about --window", w, code, errText)
		}
	}
	if code, _, _ := execCLI(t, env, "speed", "--window", "abc"); code != 1 {
		t.Errorf("--window abc: exit %d, want 1", code)
	}
}

func TestSpeedMissingStoreIsExit2(t *testing.T) {
	env := newTestEnv(t)
	if code, _, errText := execCLI(t, env, "speed"); code != 2 || !strings.Contains(errText, "sentineld") {
		t.Errorf("exit %d, stderr %q, want exit 2 mentioning sentineld", code, errText)
	}
}
