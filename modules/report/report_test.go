// modules/report/report_test.go
// Tests for the report Builder and for the Markdown and JSON exporters.
// Used by go test only; depends on modules/domain, modules/store, modules/usage and the standard library.

package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

// testNow is the clock of the tests: 15:00 UTC on 19 December 2026.
var testNow = time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)

func at(day, hour, min, sec int) time.Time {
	return time.Date(2026, 12, day, hour, min, sec, 0, time.UTC)
}

func metric(ts time.Time, source, name string, labels domain.Labels, v float64) domain.Metric {
	return domain.Metric{Timestamp: ts, Source: source, Metric: name, Labels: labels, Value: v}
}

func iface(name string) domain.Labels  { return domain.Labels{"iface": name} }
func target(name string) domain.Labels { return domain.Labels{"target": name} }

// openStore creates a store at a temporary path, lets seed fill it, and returns it open read-only.
func openStore(t *testing.T, seed func(ctx context.Context, w *store.Writer)) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.db")
	rw, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	w, err := rw.Writer()
	if err != nil {
		t.Fatalf("writer: %v", err)
	}
	if seed != nil {
		seed(context.Background(), w)
	}
	if err := rw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	ro, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatalf("open read-only: %v", err)
	}
	t.Cleanup(func() { _ = ro.Close() })
	return ro, path
}

const (
	kib = 1024
	mib = 1024 * 1024
)

// seedFixture writes:
//
//   - cumulative counters of eth0 and wlan0 on the 17th, 18th and 19th;
//   - rates: eth0 1000/2000 and wlan0 10/20 are the newest, older eth0 samples must lose;
//   - ping: 1.1.1.1 up with 12.5 ms (it was down before), 8.8.8.8 down, no rtt;
//   - events: #1 open error, #2 closed warning, #3 closed info outside the 24h window.
func seedFixture(ctx context.Context, w *store.Writer) {
	ms := []domain.Metric{
		metric(at(17, 12, 0, 0), "iface", "rx_bytes", iface("eth0"), 0),
		metric(at(18, 12, 0, 0), "iface", "rx_bytes", iface("eth0"), 1*mib),
		metric(at(19, 1, 0, 0), "iface", "rx_bytes", iface("eth0"), 2*mib),
		metric(at(19, 2, 0, 0), "iface", "rx_bytes", iface("eth0"), 3*mib),
		metric(at(17, 12, 0, 0), "iface", "tx_bytes", iface("eth0"), 0),
		metric(at(18, 12, 0, 0), "iface", "tx_bytes", iface("eth0"), 2*kib),
		metric(at(19, 1, 0, 0), "iface", "tx_bytes", iface("eth0"), 3*kib),
		metric(at(19, 2, 0, 0), "iface", "tx_bytes", iface("eth0"), 3*kib+512),
		metric(at(19, 1, 0, 0), "iface", "rx_bytes", iface("wlan0"), 0),
		metric(at(19, 2, 0, 0), "iface", "rx_bytes", iface("wlan0"), 1536),
		metric(at(19, 1, 0, 0), "iface", "tx_bytes", iface("wlan0"), 0),
		metric(at(19, 2, 0, 0), "iface", "tx_bytes", iface("wlan0"), 100),

		metric(at(19, 14, 0, 0), "iface", "rx_rate", iface("eth0"), 1),
		metric(at(19, 14, 0, 0), "iface", "tx_rate", iface("eth0"), 2),
		metric(at(19, 14, 59, 50), "iface", "rx_rate", iface("eth0"), 1000),
		metric(at(19, 14, 59, 50), "iface", "tx_rate", iface("eth0"), 2000),
		metric(at(19, 14, 59, 55), "iface", "rx_rate", iface("wlan0"), 10),
		metric(at(19, 14, 59, 55), "iface", "tx_rate", iface("wlan0"), 20),

		metric(at(19, 14, 50, 0), "ping", "ok", target("1.1.1.1"), 0),
		metric(at(19, 14, 59, 58), "ping", "ok", target("1.1.1.1"), 1),
		metric(at(19, 14, 59, 58), "ping", "rtt_ms", target("1.1.1.1"), 12.5),
		metric(at(19, 14, 59, 58), "ping", "ok", target("8.8.8.8"), 0),
	}
	if _, err := w.WriteMetrics(ctx, ms); err != nil {
		panic(err)
	}

	open := domain.Event{
		Type: "internet_down", Severity: domain.SeverityError, StartedAt: at(19, 14, 0, 0),
		Labels: domain.Labels{"target": "1.1.1.1"}, Payload: map[string]any{"failures": 3},
	}
	warn := domain.Event{Type: "dns_failure", Severity: domain.SeverityWarning, StartedAt: at(19, 12, 0, 0)}
	info := domain.Event{Type: "link_flap", Severity: domain.SeverityInfo, StartedAt: at(17, 10, 0, 0)}
	for i, ev := range []domain.Event{open, warn, info} {
		id, err := w.WriteEvent(ctx, ev)
		if err != nil {
			panic(err)
		}
		switch i {
		case 1:
			err = w.CloseEvent(ctx, id, at(19, 12, 30, 0))
		case 2:
			err = w.CloseEvent(ctx, id, at(17, 11, 0, 0))
		}
		if err != nil {
			panic(err)
		}
	}
}

func schemaV1(context.Context) (int, error) { return 1, nil }

// fixtureBuilder returns a Builder over the seeded store, with the clock at now.
func fixtureBuilder(t *testing.T, now time.Time, opts ...Option) *Builder {
	t.Helper()
	st, path := openStore(t, seedFixture)
	opts = append([]Option{WithClock(func() time.Time { return now }), WithSchemaVersionFunc(schemaV1)}, opts...)
	return NewBuilder(st.Reader(), path, opts...)
}

func TestBuildPopulatesEverySection(t *testing.T) {
	b := fixtureBuilder(t, testNow)
	rep, err := b.Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	s := rep.Summary
	if !s.GeneratedAt.Equal(testNow) || s.Window != "24h0m0s" || s.StorePath != b.Path || s.SchemaVersion != 1 {
		t.Errorf("summary = %+v", s)
	}
	if !s.LastMetricAt.Equal(at(19, 14, 59, 58)) {
		t.Errorf("LastMetricAt = %v, want 14:59:58", s.LastMetricAt)
	}
	if s.DaemonStale || s.DaemonStaleAfter != 30*time.Second {
		t.Errorf("DaemonStale = %v after %v, want fresh with the 30s default", s.DaemonStale, s.DaemonStaleAfter)
	}

	if len(rep.Interfaces) != 2 || rep.Interfaces[0].Iface != "eth0" || rep.Interfaces[1].Iface != "wlan0" {
		t.Fatalf("interfaces = %+v, want [eth0 wlan0]", rep.Interfaces)
	}
	if e := rep.Interfaces[0]; e.RxRate != 1000 || e.TxRate != 2000 || !e.At.Equal(at(19, 14, 59, 50)) {
		t.Errorf("eth0 = %+v, want the newest rates 1000/2000", e)
	}
	if w := rep.Interfaces[1]; w.RxRate != 10 || w.TxRate != 20 {
		t.Errorf("wlan0 = %+v", w)
	}

	if len(rep.Probes) != 2 || rep.Probes[0].Target != "1.1.1.1" || rep.Probes[1].Target != "8.8.8.8" {
		t.Fatalf("probes = %+v, want [1.1.1.1 8.8.8.8]", rep.Probes)
	}
	if p := rep.Probes[0]; p.OK != 1 || p.RTTMs != 12.5 || !p.At.Equal(at(19, 14, 59, 58)) {
		t.Errorf("1.1.1.1 = %+v, want the newest sample: ok, 12.5 ms", p)
	}
	if p := rep.Probes[1]; p.OK != 0 || p.RTTMs != 0 {
		t.Errorf("8.8.8.8 = %+v, want down with unknown rtt", p)
	}

	if len(rep.Events) != 2 {
		t.Fatalf("events = %+v, want the two inside the window", rep.Events)
	}
	warn, open := rep.Events[0], rep.Events[1] // oldest first
	if warn.ID != 2 || warn.Type != "dns_failure" || warn.EndedAt == nil || !warn.EndedAt.Equal(at(19, 12, 30, 0)) {
		t.Errorf("first event = %+v, want the closed warning", warn)
	}
	if open.ID != 1 || open.Severity != domain.SeverityError || open.EndedAt != nil ||
		open.Labels["target"] != "1.1.1.1" || fmt.Sprint(open.Payload["failures"]) != "3" {
		t.Errorf("second event = %+v, want the open error with labels and payload", open)
	}
	if rep.OpenEvents != 1 {
		t.Errorf("OpenEvents = %d, want 1", rep.OpenEvents)
	}

	// Day: eth0 1 MiB rx / 512 B tx, wlan0 1536 B rx / 100 B tx. The first sample of the day has no reference in it.
	if rep.UsageDay.TotalRx != mib+1536 || rep.UsageDay.TotalTx != 512+100 {
		t.Errorf("day usage = %d / %d, want %d / 612", rep.UsageDay.TotalRx, rep.UsageDay.TotalTx, mib+1536)
	}
	if rep.UsageDay.Period != usage.PeriodDay || len(rep.UsageDay.Buckets) != 2 {
		t.Errorf("day usage = %+v", rep.UsageDay)
	}
	// Month: eth0 3 MiB rx / 3.5 KiB tx, plus wlan0.
	if rep.UsageMonth.TotalRx != 3*mib+1536 || rep.UsageMonth.TotalTx != 2*kib+kib+512+100 {
		t.Errorf("month usage = %d / %d", rep.UsageMonth.TotalRx, rep.UsageMonth.TotalTx)
	}
	p := rep.Projection
	if p.SpentRx != rep.UsageMonth.TotalRx || p.DaysInMonth != 31 || p.DaysElapsed != 18.625 || p.ProjRx <= p.SpentRx {
		t.Errorf("projection = %+v, want the month so far extrapolated over 31 days", p)
	}
}

func TestBuildDaemonStaleness(t *testing.T) {
	// The newest metric is at 14:59:58.
	tests := []struct {
		name  string
		now   time.Time
		stale bool
	}{
		{"fresh", testNow, false},
		{"exactly at the limit", at(19, 14, 59, 58).Add(30 * time.Second), false},
		{"just past the limit", at(19, 14, 59, 58).Add(31 * time.Second), true},
		{"minutes old", testNow.Add(5 * time.Minute), true},
	}
	for _, tt := range tests {
		rep, err := fixtureBuilder(t, tt.now).Build(context.Background())
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if rep.Summary.DaemonStale != tt.stale {
			t.Errorf("%s: DaemonStale = %v, want %v", tt.name, rep.Summary.DaemonStale, tt.stale)
		}
	}

	rep, err := fixtureBuilder(t, testNow.Add(5*time.Minute), WithStaleAfter(time.Hour)).Build(context.Background())
	if err != nil || rep.Summary.DaemonStale || rep.Summary.DaemonStaleAfter != time.Hour {
		t.Errorf("with WithStaleAfter(1h): stale = %v, after = %v, %v", rep.Summary.DaemonStale, rep.Summary.DaemonStaleAfter, err)
	}
}

func TestBuildWindow(t *testing.T) {
	rep, err := fixtureBuilder(t, testNow, WithWindow(7*24*time.Hour)).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Events) != 3 || rep.Summary.Window != "168h0m0s" {
		t.Errorf("window %s: %d events, want all 3", rep.Summary.Window, len(rep.Events))
	}

	rep, err = fixtureBuilder(t, testNow, WithWindow(time.Hour)).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Only the open event started within the last hour; OpenEvents does not depend on the window.
	if len(rep.Events) != 1 || rep.Events[0].ID != 1 || rep.OpenEvents != 1 {
		t.Errorf("1h window: events %+v, open %d", rep.Events, rep.OpenEvents)
	}
}

func TestBuildEmptyStore(t *testing.T) {
	st, path := openStore(t, nil)
	b := NewBuilder(st.Reader(), path, WithClock(func() time.Time { return testNow }))
	rep, err := b.Build(context.Background())
	if err != nil {
		t.Fatalf("Build on an empty store: %v", err)
	}
	s := rep.Summary
	if !s.LastMetricAt.IsZero() || !s.DaemonStale || s.SchemaVersion != 0 || !s.GeneratedAt.Equal(testNow) {
		t.Errorf("summary = %+v, want no metrics, stale, schema 0 (no function given)", s)
	}
	if len(rep.Interfaces) != 0 || len(rep.Probes) != 0 || len(rep.Events) != 0 || rep.OpenEvents != 0 {
		t.Errorf("report = %+v, want empty sections", rep)
	}
	if rep.Interfaces == nil || rep.Probes == nil || rep.Events == nil {
		t.Error("empty sections must be empty slices, not nil, so JSON shows [] rather than null")
	}
	if rep.UsageDay.TotalRx != 0 || len(rep.UsageDay.Buckets) != 0 || rep.UsageMonth.TotalTx != 0 || rep.Projection.SpentRx != 0 {
		t.Errorf("usage = %+v / %+v / %+v, want zeros", rep.UsageDay, rep.UsageMonth, rep.Projection)
	}
}

func TestBuildErrors(t *testing.T) {
	if _, err := NewBuilder(nil, "x").Build(context.Background()); err == nil {
		t.Error("Build without a reader: error = nil")
	}

	st, path := openStore(t, nil)
	for _, w := range []time.Duration{0, -time.Hour} {
		if _, err := NewBuilder(st.Reader(), path, WithWindow(w)).Build(context.Background()); err == nil {
			t.Errorf("Build with window %v: error = nil, want an error", w)
		}
	}

	boom := errors.New("boom")
	b := NewBuilder(st.Reader(), path, WithSchemaVersionFunc(func(context.Context) (int, error) { return 0, boom }))
	if _, err := b.Build(context.Background()); !errors.Is(err, boom) {
		t.Errorf("schema version error = %v, want it wrapped", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewBuilder(st.Reader(), path).Build(ctx); err == nil {
		t.Error("Build with a canceled context: error = nil, want the read error")
	}
}

func TestBuildWithStoreSchemaVersion(t *testing.T) {
	st, path := openStore(t, nil)
	rep, err := NewBuilder(st.Reader(), path, WithSchemaVersionFunc(st.SchemaVersion)).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Summary.SchemaVersion < 1 {
		t.Errorf("SchemaVersion = %d, want the version of the store (>= 1)", rep.Summary.SchemaVersion)
	}
}

func TestBuilderDefaults(t *testing.T) {
	st, path := openStore(t, nil)
	b := NewBuilder(st.Reader(), path, WithClock(nil)) // a nil clock is ignored
	if b.Window != 24*time.Hour || b.StaleAfter != 30*time.Second || b.Clock == nil || b.SchemaVersion != nil {
		t.Errorf("defaults = window %v, stale %v, clock nil %v", b.Window, b.StaleAfter, b.Clock == nil)
	}
	rep, err := b.Build(context.Background())
	if err != nil || time.Since(rep.Summary.GeneratedAt) > time.Minute || rep.Summary.GeneratedAt.Location() != time.UTC {
		t.Errorf("default clock: generated at %v, %v", rep.Summary.GeneratedAt, err)
	}
}

func TestBuildConcurrently(t *testing.T) {
	b := fixtureBuilder(t, testNow)
	var wg sync.WaitGroup
	errs := make(chan string, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rep, err := b.Build(context.Background())
			switch {
			case err != nil:
				errs <- err.Error()
			case len(rep.Events) != 2 || rep.OpenEvents != 1 || len(rep.Interfaces) != 2:
				errs <- "concurrent Build returned a different report"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
}

func buildFixture(t *testing.T, now time.Time) Report {
	t.Helper()
	rep, err := fixtureBuilder(t, now).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func markdownOf(t *testing.T, r Report) string {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteMarkdown(&buf, r); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestWriteMarkdownSectionsInOrder(t *testing.T) {
	md := markdownOf(t, buildFixture(t, testNow))

	headings := []string{
		"# dsrnet-sentinel report",
		"## Summary",
		"## Interfaces",
		"## Probes",
		"## Events",
		"## Usage (day)",
		"## Usage (month)",
		"## Projection",
	}
	pos := -1
	for _, h := range headings {
		i := strings.Index(md, "\n"+h+"\n")
		if h == headings[0] {
			i = strings.Index("\n"+md, "\n"+h+"\n")
		}
		if i < 0 {
			t.Fatalf("missing heading %q in:\n%s", h, md)
		}
		if i <= pos {
			t.Errorf("heading %q is out of order", h)
		}
		pos = i
	}

	for _, want := range []string{
		"_Generated 2026-12-19T15:00:00Z · window 24h0m0s · store ",
		" · schema v1_",
		"- Last metric: 2026-12-19T14:59:58Z",
		"- Daemon: fresh",
		"| IFACE | RX (B/s) | TX (B/s) | AT |",
		"| eth0 | 1000 | 2000 | 2026-12-19T14:59:50Z |",
		"| TARGET | OK | RTT (ms) | AT |",
		"| 1.1.1.1 | yes | 12.50 | 2026-12-19T14:59:58Z |",
		"| 8.8.8.8 | no | - | 2026-12-19T14:59:58Z |",
		"Total in window: 2 · Open: 1",
		"### dns_failure (1)",
		"- **dns_failure** (warning) at 2026-12-19T12:00:00Z · 30m",
		"### internet_down (1)",
		"- **internet_down** (error) at 2026-12-19T14:00:00Z · open",
		`  labels: target=1.1.1.1 · payload: {"failures":3}`,
		"Total: RX 1.0 MiB · TX 612 B",
		"| eth0 | 1.0 MiB | 512 B |",
		"| wlan0 | 1.5 KiB | 100 B |",
		"| **TOTAL** | 1.0 MiB | 612 B |",
		"Total: RX 3.0 MiB · TX 3.6 KiB",
		"- Spent so far: RX 3.0 MiB",
		"- Elapsed: 18.6 of 31 days (60%)",
		"- Projected for the month: RX ",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "link_flap") {
		t.Error("an event outside the window is listed")
	}
	if !strings.HasSuffix(md, "\n") || strings.HasSuffix(md, "\n\n") {
		t.Errorf("output must end with exactly one newline, ends with %q", md[max(0, len(md)-5):])
	}
}

func TestWriteMarkdownStaleDaemon(t *testing.T) {
	md := markdownOf(t, buildFixture(t, testNow.Add(5*time.Minute)))
	if !strings.Contains(md, "- Daemon: stale (last metric 5m2s ago)") {
		t.Errorf("Markdown lacks the stale age:\n%s", md)
	}
}

func TestWriteMarkdownEmptyReport(t *testing.T) {
	st, path := openStore(t, nil)
	rep, err := NewBuilder(st.Reader(), path, WithClock(func() time.Time { return testNow })).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	md := markdownOf(t, rep)
	for _, want := range []string{
		"- Last metric: never",
		"- Daemon: stale (no metrics yet)",
		"_no interface data_",
		"_no probe data_",
		"Total in window: 0 · Open: 0",
		"_no events in window_",
		"_no usage data_",
		"## Projection",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, md)
		}
	}
	if strings.Count(md, "_no usage data_") != 2 {
		t.Errorf("want the day and month usage sections both empty:\n%s", md)
	}
	if strings.Contains(md, "| --- |") {
		t.Error("an empty report must have no tables")
	}
}

func TestWriteMarkdownHumanBytes(t *testing.T) {
	tests := []struct {
		n    uint64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{1048575, "1.0 MiB"}, // rounds up to the next unit instead of printing 1024.0 KiB
		{1048576, "1.0 MiB"},
		{1073741824, "1.0 GiB"},
		{5 * 1073741824, "5.0 GiB"},
		{1 << 40, "1.0 TiB"},
	}
	for _, tt := range tests {
		r := Report{UsageDay: usage.Result{
			TotalRx: tt.n,
			Buckets: []usage.Bucket{{Iface: "eth0", RxBytes: tt.n}},
		}}
		md := markdownOf(t, r)
		if want := "Total: RX " + tt.want + " · TX 0 B"; !strings.Contains(md, want) {
			t.Errorf("%d bytes: Markdown lacks %q", tt.n, want)
		}
		if want := "| eth0 | " + tt.want + " | 0 B |"; !strings.Contains(md, want) {
			t.Errorf("%d bytes: Markdown lacks %q", tt.n, want)
		}
		if got := humanBytes(tt.n); got != tt.want {
			t.Errorf("humanBytes(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestWriteMarkdownEscapesTableCells(t *testing.T) {
	r := Report{Probes: []ProbeRow{{Target: "a|b\nc", OK: 1, RTTMs: 1, At: testNow}}}
	md := markdownOf(t, r)
	if !strings.Contains(md, `| a\|b c | yes |`) {
		t.Errorf("cell not escaped:\n%s", md)
	}
}

func TestWriteMarkdownProbeWithoutRTT(t *testing.T) {
	r := Report{Probes: []ProbeRow{{Target: "x", OK: 1, RTTMs: 0, At: testNow}}}
	if md := markdownOf(t, r); !strings.Contains(md, "| x | yes | - |") {
		t.Errorf("an up probe with unknown rtt must show \"-\":\n%s", md)
	}
}

func TestWriteMarkdownUnknownSeverity(t *testing.T) {
	r := Report{Events: []EventRow{{Type: "x", StartedAt: testNow}}}
	if md := markdownOf(t, r); !strings.Contains(md, "- **x** (unknown) at ") {
		t.Errorf("empty severity must show as unknown:\n%s", md)
	}
}

type failWriter struct{}

var errWrite = errors.New("disk full")

func (failWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestExportersReturnWriterErrors(t *testing.T) {
	rep := buildFixture(t, testNow)
	if err := WriteMarkdown(failWriter{}, rep); !errors.Is(err, errWrite) {
		t.Errorf("WriteMarkdown error = %v, want the writer error", err)
	}
	if err := WriteJSON(failWriter{}, rep); !errors.Is(err, errWrite) {
		t.Errorf("WriteJSON error = %v, want the writer error", err)
	}
}

func TestWriteJSONRoundTrip(t *testing.T) {
	rep := buildFixture(t, testNow)
	var buf bytes.Buffer
	if err := WriteJSON(&buf, rep); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !json.Valid(buf.Bytes()) || !strings.HasSuffix(out, "\n") {
		t.Fatalf("output is not valid JSON ending in a newline:\n%s", out)
	}
	for _, key := range []string{`"summary"`, `"generated_at"`, `"open_events"`, `"usage_day"`, `"usage_month"`, `"projection"`, `"rx_rate"`, `"total_rx"`} {
		if !strings.Contains(out, key) {
			t.Errorf("JSON lacks the key %s", key)
		}
	}
	if !strings.Contains(out, `"generated_at": "2026-12-19T15:00:00Z"`) {
		t.Errorf("generated_at is not RFC 3339 UTC:\n%s", out)
	}

	var back Report
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !back.Summary.GeneratedAt.Equal(rep.Summary.GeneratedAt) || back.OpenEvents != rep.OpenEvents ||
		len(back.Events) != len(rep.Events) || back.Summary.SchemaVersion != 1 ||
		back.Summary.DaemonStaleAfter != 30*time.Second || !back.Summary.LastMetricAt.Equal(rep.Summary.LastMetricAt) {
		t.Errorf("round trip changed the report:\n got %+v\nwant %+v", back.Summary, rep.Summary)
	}
	if len(back.Interfaces) != 2 || back.UsageMonth.TotalRx != rep.UsageMonth.TotalRx ||
		back.Projection.ProjRx != rep.Projection.ProjRx || len(back.UsageDay.Buckets) != 2 {
		t.Errorf("round trip changed the sections: %+v", back)
	}
	if back.Events[1].EndedAt != nil || back.Events[0].EndedAt == nil {
		t.Errorf("round trip changed ended_at: %+v", back.Events)
	}
}

func TestWriteJSONEmptyReportUsesArrays(t *testing.T) {
	st, path := openStore(t, nil)
	rep, err := NewBuilder(st.Reader(), path, WithClock(func() time.Time { return testNow })).Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, rep); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"interfaces": []`, `"probes": []`, `"events": []`, `"buckets": []`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("JSON lacks %s:\n%s", want, buf.String())
		}
	}
}

func TestWriteJSONDoesNotEscapeHTML(t *testing.T) {
	r := Report{Summary: SummarySection{StorePath: "/data/<a&b>.db"}}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"/data/<a&b>.db"`) {
		t.Errorf("HTML characters were escaped:\n%s", buf.String())
	}
}
