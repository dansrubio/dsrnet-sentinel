// modules/cmd/sentinel/report_test.go
// Tests for "sentinel report": Markdown and JSON output, flag validation and the empty-store exit code.
// Used by go test only; depends on the fixtures of common_test.go and modules/report.

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/report"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// seedReport adds counters of today to the standard fixture: rates, pings,
// three events (one of them open) and usage.
func (e testEnv) seedReport(t *testing.T) {
	t.Helper()
	e.seedStandard(t)
	now := time.Now().UTC()
	e.seed(t, func(ctx context.Context, w *store.Writer) {
		m := func(ago time.Duration, v float64) domain.Metric {
			return domain.Metric{Timestamp: now.Add(-ago), Source: "iface", Metric: "rx_bytes", Labels: domain.Labels{"iface": "eth0"}, Value: v}
		}
		if _, err := w.WriteMetrics(ctx, []domain.Metric{m(200*time.Millisecond, 1000), m(100*time.Millisecond, 3048)}); err != nil {
			t.Fatalf("write metrics: %v", err)
		}
	})
}

func TestReportMarkdown(t *testing.T) {
	skipNearMidnight(t)
	env := newTestEnv(t)
	env.seedReport(t)

	code, out, errText := execCLI(t, env, "report", "--output", "markdown")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	for _, want := range []string{
		"# dsrnet-sentinel report", "## Summary", "## Interfaces", "## Probes", "## Events",
		"## Usage (day)", "## Usage (month)", "## Projection",
		"| eth0 | 1000 | 2000 |", "| 1.1.1.1 | yes | 12.50 |",
		"Total in window: 3 · Open: 2", "**internet_down**", "2.0 KiB",
		env.dbPath,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, out)
		}
	}
}

func TestReportDefaultsToMarkdownAndIsIndependentOfFormat(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)
	// In a pipe the global --format would be json; the report ignores it.
	for _, args := range [][]string{{"report"}, {"report", "--format", "json"}, {"report", "--format", "csv"}} {
		code, out, errText := execCLI(t, env, args...)
		if code != 0 || !strings.HasPrefix(out, "# dsrnet-sentinel report\n") {
			t.Errorf("%v: exit %d, output starts %q (stderr: %s)", args, code, out[:min(len(out), 30)], errText)
		}
	}
}

func TestReportJSON(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t)

	before := time.Now().UTC().Add(-time.Second)
	code, out, errText := execCLI(t, env, "report", "--output", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errText)
	}
	rep := decodeJSON[report.Report](t, out)
	if rep.Summary.GeneratedAt.Before(before) || rep.Summary.GeneratedAt.After(time.Now().UTC().Add(time.Second)) {
		t.Errorf("generated_at = %v, want now", rep.Summary.GeneratedAt)
	}
	if rep.OpenEvents != 2 || len(rep.Events) != 3 {
		t.Errorf("open events %d, events %d, want 2 and 3", rep.OpenEvents, len(rep.Events))
	}
	if rep.Summary.StorePath != env.dbPath || rep.Summary.SchemaVersion < 1 || rep.Summary.Window != "24h0m0s" {
		t.Errorf("summary = %+v", rep.Summary)
	}
	if rep.Summary.DaemonStale {
		t.Error("daemon_stale = true, want false for fresh data")
	}
	if len(rep.Interfaces) != 2 || len(rep.Probes) != 2 {
		t.Errorf("interfaces %d, probes %d, want 2 and 2", len(rep.Interfaces), len(rep.Probes))
	}
}

func TestReportWindow(t *testing.T) {
	env := newTestEnv(t)
	env.seedStandard(t) // events started 2h, 30m and 10m ago

	_, out, _ := execCLI(t, env, "report", "--output", "json", "--window", "1h")
	rep := decodeJSON[report.Report](t, out)
	if len(rep.Events) != 2 || rep.Summary.Window != "1h0m0s" {
		t.Errorf("window %s: %d events, want 2", rep.Summary.Window, len(rep.Events))
	}
	_, out, _ = execCLI(t, env, "report", "--output", "JSON", "--window", "168h") // --output is case-insensitive
	if rep := decodeJSON[report.Report](t, out); len(rep.Events) != 3 {
		t.Errorf("168h: %d events, want 3", len(rep.Events))
	}
}

func TestReportInvalidFlagsAreExit1(t *testing.T) {
	env := newTestEnv(t) // no database: flags are checked before the store is opened
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"report", "--output", "bogus"}, `invalid --output "bogus"`},
		{[]string{"report", "--output", "csv"}, `invalid --output "csv"`},
		{[]string{"report", "--window", "0"}, "--window must be > 0"},
		{[]string{"report", "--window", "0s"}, "--window must be > 0"},
		{[]string{"report", "--window", "-1h"}, "--window must be > 0"},
		{[]string{"report", "--window", "abc"}, "window"},
		{[]string{"report", "extra"}, "unknown command"},
	}
	for _, tt := range tests {
		code, out, errText := execCLI(t, env, tt.args...)
		if code != 1 || !strings.Contains(errText, tt.want) || out != "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want exit 1 with %q", tt.args, code, out, errText, tt.want)
		}
	}
}

func TestReportEmptyStoreIsExit2(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, nil)
	for _, out := range []string{"markdown", "json"} {
		code, stdout, errText := execCLI(t, env, "report", "--output", out)
		if code != 2 || stdout != "" || !strings.Contains(errText, "sentineld") {
			t.Errorf("--output %s: exit %d, stdout %q, stderr %q, want exit 2 mentioning sentineld", out, code, stdout, errText)
		}
	}
}

func TestReportMissingStoreIsExit2(t *testing.T) {
	env := newTestEnv(t)
	if code, _, errText := execCLI(t, env, "report"); code != 2 || !strings.Contains(errText, "sentineld") {
		t.Errorf("exit %d, stderr %q, want exit 2 mentioning sentineld", code, errText)
	}
}

func TestReportEventsOnlyIsNotNoData(t *testing.T) {
	env := newTestEnv(t)
	env.seed(t, func(ctx context.Context, w *store.Writer) {
		if _, err := w.WriteEvent(ctx, domain.Event{Type: "internet_down", Severity: domain.SeverityError, StartedAt: time.Now().UTC().Add(-time.Minute)}); err != nil {
			t.Fatal(err)
		}
	})
	code, out, errText := execCLI(t, env, "report")
	if code != 0 || !strings.Contains(out, "stale (no metrics yet)") {
		t.Errorf("exit %d, stderr %q, want exit 0 and a stale daemon", code, errText)
	}
}
