// modules/alerts/engine_test.go
// Tests for the alert engine against a real SQLite store and a fake clock.
// Used by go test; depends on modules/domain and modules/store.

package alerts

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// testClock is a clock the tests move by hand. It starts in the past, because
// the store rejects timestamps in the future.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func newTestClock() *testClock {
	return &testClock{t: time.Now().Add(-time.Hour).Truncate(time.Second).UTC()}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// recorder is a Notifier that keeps what it is sent.
type recorder struct {
	mu     sync.Mutex
	events []domain.Event
	err    error
}

func (r *recorder) Notify(_ context.Context, ev domain.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
	return r.err
}

func (r *recorder) all() []domain.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.Event(nil), r.events...)
}

type harness struct {
	t     *testing.T
	eng   *Engine
	st    *store.Store
	clock *testClock
	rec   map[string]*recorder
	logs  *bytes.Buffer
}

func newHarness(t *testing.T, rules []Rule, notifierNames ...string) *harness {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	w, err := st.Writer()
	if err != nil {
		t.Fatalf("Writer: %v", err)
	}
	h := &harness{t: t, st: st, clock: newTestClock(), rec: map[string]*recorder{}, logs: &bytes.Buffer{}}
	notifiers := map[string]Notifier{}
	for _, n := range notifierNames {
		h.rec[n] = &recorder{}
		notifiers[n] = h.rec[n]
	}
	h.eng, err = New(Options{
		Rules:     rules,
		Writer:    w,
		Reader:    st.Reader(),
		Notifiers: notifiers,
		Logger:    slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Clock:     h.clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return h
}

// feed advances the clock by step (when positive) and sends one batch.
func (h *harness) feed(step time.Duration, ms ...domain.Metric) error {
	h.t.Helper()
	h.clock.Advance(step)
	return h.eng.OnMetrics(context.Background(), ms)
}

func (h *harness) mustFeed(step time.Duration, ms ...domain.Metric) {
	h.t.Helper()
	if err := h.feed(step, ms...); err != nil {
		h.t.Fatalf("OnMetrics: %v", err)
	}
}

func (h *harness) events() []domain.Event {
	h.t.Helper()
	evs, err := h.st.Reader().Events(context.Background(), store.EventFilter{})
	if err != nil {
		h.t.Fatalf("Events: %v", err)
	}
	return evs
}

func (h *harness) notes(name string) int { return len(h.rec[name].all()) }

func metric(source, name string, labels domain.Labels, v float64) domain.Metric {
	return domain.Metric{Timestamp: time.Now().UTC(), Source: source, Metric: name, Labels: labels, Value: v}
}

func pingDown(target string) domain.Metric {
	return metric("ping", "ok", domain.Labels{"target": target}, 0)
}

func pingUp(target string) domain.Metric { return pingRTT(target, 20) }

func pingRTT(target string, rtt float64) domain.Metric {
	return metric("ping", "rtt_ms", domain.Labels{"target": target, "method": "icmp-udp"}, rtt)
}

func pingLoss(target string, loss float64) domain.Metric {
	return metric("ping", "loss_percent", domain.Labels{"target": target}, loss)
}

func dnsOK(host, resolver string, ok float64) domain.Metric {
	return metric("dns", "ok", domain.Labels{"host": host, "resolver": resolver}, ok)
}

func downRule(threshold int) Rule {
	return Rule{
		Name: "wan-down", Type: RuleInternetDown, Target: "1.1.1.1", FailureThreshold: threshold,
		Severity: domain.SeverityCritical, Cooldown: 5 * time.Minute, Notifiers: []string{"rec"},
	}
}

func latencyRule() Rule {
	return Rule{
		Name: "slow", Type: RuleHighLatency, Target: "8.8.8.8", ThresholdMS: 100, Duration: 30 * time.Second,
		Severity: domain.SeverityWarning, Cooldown: 5 * time.Minute, Notifiers: []string{"rec"},
	}
}

func dnsRule(threshold int) Rule {
	return Rule{
		Name: "dns-down", Type: RuleDNSFailure, Host: "example.com", FailureThreshold: threshold,
		Severity: domain.SeverityError, Cooldown: 5 * time.Minute, Notifiers: []string{"rec"},
	}
}

func TestInternetDownOpensAndClosesEvent(t *testing.T) {
	h := newHarness(t, []Rule{downRule(3)}, "rec")
	step := 2 * time.Second

	h.mustFeed(step, pingDown("1.1.1.1"))
	h.mustFeed(step, pingDown("1.1.1.1"))
	if n := len(h.events()); n != 0 {
		t.Fatalf("events after 2 failures = %d, want 0", n)
	}
	h.mustFeed(step, pingDown("1.1.1.1"))
	evs := h.events()
	if len(evs) != 1 {
		t.Fatalf("events after 3 failures = %d, want 1", len(evs))
	}
	ev := evs[0]
	if ev.Type != "internet_down" || ev.Severity != domain.SeverityCritical || !ev.IsOpen() {
		t.Errorf("event = %+v, want open internet_down/critical", ev)
	}
	if want := (domain.Labels{"rule": "wan-down", "target": "1.1.1.1"}); !ev.Labels.Equal(want) {
		t.Errorf("labels = %v, want %v", ev.Labels, want)
	}
	if ev.Payload["rule"] != "wan-down" || ev.Payload["threshold"] != float64(3) || ev.Payload["observed"] != float64(3) {
		t.Errorf("payload = %v", ev.Payload)
	}
	if !ev.StartedAt.Equal(h.clock.Now()) {
		t.Errorf("started at %s, want the clock %s", ev.StartedAt, h.clock.Now())
	}

	// A fourth failure keeps the same event.
	h.mustFeed(step, pingDown("1.1.1.1"))
	if n := len(h.events()); n != 1 {
		t.Fatalf("events after 4 failures = %d, want 1", n)
	}

	// One answer closes it.
	h.mustFeed(step, pingUp("1.1.1.1"))
	evs = h.events()
	if len(evs) != 1 || evs[0].EndedAt == nil || !evs[0].EndedAt.Equal(h.clock.Now()) {
		t.Fatalf("after recovery: %+v", evs)
	}

	// Three more failures open a second event.
	for range 3 {
		h.mustFeed(step, pingDown("1.1.1.1"))
	}
	evs = h.events()
	if len(evs) != 2 || evs[0].IsOpen() || !evs[1].IsOpen() {
		t.Fatalf("events = %+v, want one closed and one open", evs)
	}
	if got := h.notes("rec"); got != 1 {
		t.Errorf("notifications = %d, want 1 (the second episode is inside the cooldown)", got)
	}
}

func TestInternetDownCountsTotalLossAsDown(t *testing.T) {
	h := newHarness(t, []Rule{downRule(2)}, "rec")
	// The sampler reports a ping with no answer at all as rtt 0 and 100% loss.
	for range 2 {
		h.mustFeed(time.Second, pingRTT("1.1.1.1", 0), pingLoss("1.1.1.1", 100))
	}
	if n := len(h.events()); n != 1 {
		t.Fatalf("events = %d, want 1", n)
	}
	h.mustFeed(time.Second, pingRTT("1.1.1.1", 12), pingLoss("1.1.1.1", 0))
	if evs := h.events(); evs[0].IsOpen() {
		t.Error("event still open after a ping that answered")
	}
}

func TestExplicitOKClearsAndUnknownLeavesStateAlone(t *testing.T) {
	h := newHarness(t, []Rule{downRule(2)}, "rec")
	other := metric("ping", "ok", domain.Labels{"target": "9.9.9.9"}, 0)
	netdev := metric("iface", "rx_rate", domain.Labels{"iface": "eth0"}, 10)

	h.mustFeed(time.Second, pingDown("1.1.1.1"))
	h.mustFeed(time.Second, other, netdev) // no sample for 1.1.1.1: neither counts nor clears
	h.mustFeed(time.Second, netdev)
	h.mustFeed(time.Second, pingDown("1.1.1.1"))
	if n := len(h.events()); n != 1 {
		t.Fatalf("events = %d, want 1: unknown batches must not reset the count", n)
	}
	h.mustFeed(time.Second, other) // still unknown: the event stays open
	if evs := h.events(); !evs[0].IsOpen() {
		t.Fatal("an unknown batch closed the event")
	}
	h.mustFeed(time.Second, metric("ping", "ok", domain.Labels{"target": "1.1.1.1"}, 1))
	if evs := h.events(); evs[0].IsOpen() {
		t.Fatal("ok=1 did not close the event")
	}
}

func TestHighLatencyFiresAfterDuration(t *testing.T) {
	h := newHarness(t, []Rule{latencyRule()}, "rec")
	slow, fast := pingRTT("8.8.8.8", 150), pingRTT("8.8.8.8", 50)
	ten := 10 * time.Second

	h.mustFeed(0, slow)
	h.mustFeed(ten, slow)
	h.mustFeed(ten, slow)
	if n := len(h.events()); n != 0 {
		t.Fatalf("events after 20s = %d, want 0", n)
	}
	h.mustFeed(ten, slow)
	evs := h.events()
	if len(evs) != 1 {
		t.Fatalf("events after 30s = %d, want 1", len(evs))
	}
	ev := evs[0]
	if ev.Type != "high_latency" || ev.Severity != domain.SeverityWarning {
		t.Errorf("event = %+v", ev)
	}
	if want := (domain.Labels{"rule": "slow", "target": "8.8.8.8"}); !ev.Labels.Equal(want) {
		t.Errorf("labels = %v, want %v", ev.Labels, want)
	}
	if ev.Payload["threshold"] != float64(100) || ev.Payload["observed"] != float64(150) {
		t.Errorf("payload = %v", ev.Payload)
	}

	// A failed ping says nothing about latency: the event stays open.
	h.mustFeed(ten, pingDown("8.8.8.8"))
	if evs := h.events(); !evs[0].IsOpen() {
		t.Fatal("a failed ping closed the latency event")
	}

	h.mustFeed(ten, fast)
	if evs := h.events(); evs[0].IsOpen() {
		t.Fatal("a fast sample did not close the event")
	}

	// The timer starts again after a fast sample.
	h.mustFeed(ten, slow)
	h.mustFeed(ten, fast)
	h.mustFeed(ten, slow)
	h.mustFeed(ten, slow)
	h.mustFeed(ten, slow)
	if n := len(h.events()); n != 1 {
		t.Fatalf("events = %d, want 1: only 20s of continuous latency so far", n)
	}
	h.mustFeed(ten, slow)
	if n := len(h.events()); n != 2 {
		t.Fatalf("events = %d, want 2 after 30s of continuous latency", n)
	}
}

func TestDNSFailure(t *testing.T) {
	h := newHarness(t, []Rule{dnsRule(2)}, "rec")

	h.mustFeed(time.Second, dnsOK("example.com", "", 0))
	// Two resolvers in one batch: the failed one counts.
	h.mustFeed(time.Second, dnsOK("example.com", "1.1.1.1", 1), dnsOK("example.com", "9.9.9.9", 0))
	evs := h.events()
	if len(evs) != 1 || evs[0].Type != "dns_failure" || evs[0].Severity != domain.SeverityError {
		t.Fatalf("events = %+v", evs)
	}
	if want := (domain.Labels{"rule": "dns-down", "host": "example.com"}); !evs[0].Labels.Equal(want) {
		t.Errorf("labels = %v, want %v", evs[0].Labels, want)
	}
	h.mustFeed(time.Second, dnsOK("example.com", "", 1))
	if evs := h.events(); evs[0].IsOpen() {
		t.Error("event still open after a lookup that worked")
	}
	h.mustFeed(time.Second, dnsOK("example.com", "", 0))
	h.mustFeed(time.Second, dnsOK("example.com", "", 0))
	if n := len(h.events()); n != 2 {
		t.Errorf("events = %d, want 2", n)
	}
}

func TestCooldownGatesNotificationsAndSendsReminders(t *testing.T) {
	h := newHarness(t, []Rule{downRule(1)}, "rec")

	h.mustFeed(time.Second, pingDown("1.1.1.1"))
	if got := h.notes("rec"); got != 1 {
		t.Fatalf("notifications at open = %d, want 1", got)
	}
	h.mustFeed(time.Minute, pingDown("1.1.1.1"))
	h.mustFeed(3*time.Minute+59*time.Second, pingDown("1.1.1.1"))
	if got := h.notes("rec"); got != 1 {
		t.Fatalf("notifications inside the cooldown = %d, want 1", got)
	}
	h.mustFeed(time.Second, pingDown("1.1.1.1")) // exactly 5m after the first
	notes := h.rec["rec"].all()
	if len(notes) != 2 {
		t.Fatalf("notifications after the cooldown = %d, want 2", len(notes))
	}
	if _, ok := notes[0].Payload["reminder"]; ok {
		t.Error("the first notification must not be marked as a reminder")
	}
	if notes[1].Payload["reminder"] != true || notes[1].ID != notes[0].ID || notes[0].ID == 0 {
		t.Errorf("second notification = %+v, want a reminder of event %d", notes[1], notes[0].ID)
	}
	if n := len(h.events()); n != 1 {
		t.Errorf("events = %d, want 1: the cooldown never opens a second event", n)
	}
}

func TestNewEpisodeInsideCooldownIsStoredButNotNotified(t *testing.T) {
	h := newHarness(t, []Rule{downRule(1)}, "rec")
	h.mustFeed(time.Second, pingDown("1.1.1.1"))
	h.mustFeed(time.Second, pingUp("1.1.1.1"))
	h.mustFeed(time.Second, pingDown("1.1.1.1"))
	if n := len(h.events()); n != 2 {
		t.Fatalf("events = %d, want 2", n)
	}
	if got := h.notes("rec"); got != 1 {
		t.Fatalf("notifications = %d, want 1", got)
	}
	// Once the cooldown has passed, the second episode sends its reminder.
	h.mustFeed(5*time.Minute, pingDown("1.1.1.1"))
	notes := h.rec["rec"].all()
	if len(notes) != 2 || notes[1].ID != h.events()[1].ID {
		t.Fatalf("notifications = %+v, want a second one for the second event", notes)
	}
}

func TestNewRejectsBadOptions(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	w, err := st.Writer()
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	notifiers := map[string]Notifier{"rec": &recorder{}}

	badType := downRule(1)
	badType.Type = "bogus"
	badDeviceNew := downRule(1)
	badDeviceNew.Type = RuleDeviceNew // device_new rejects Target/FailureThreshold
	badThreshold := downRule(0)
	unknownNotifier := downRule(1)
	unknownNotifier.Notifiers = []string{"pager"}
	badSeverity := downRule(1)
	badSeverity.Severity = "loud"

	tests := []struct {
		name string
		opts Options
		want string
	}{
		{"no writer", Options{Logger: logger}, "writer is required"},
		{"no logger", Options{Writer: w}, "logger is required"},
		{"unknown rule type", Options{Writer: w, Logger: logger, Rules: []Rule{badType}}, "unsupported type"},
		{
			"device_new with target",
			Options{Writer: w, Logger: logger, Notifiers: notifiers, Rules: []Rule{badDeviceNew}},
			"device_new rules accept only",
		},
		{"bad threshold", Options{Writer: w, Logger: logger, Rules: []Rule{badThreshold}}, "failure threshold"},
		{"bad severity", Options{Writer: w, Logger: logger, Rules: []Rule{badSeverity}}, "invalid severity"},
		{
			"unknown notifier",
			Options{Writer: w, Logger: logger, Notifiers: notifiers, Rules: []Rule{unknownNotifier}},
			`unknown notifier "pager"`,
		},
		{
			"duplicate rule",
			Options{Writer: w, Logger: logger, Notifiers: notifiers, Rules: []Rule{downRule(1), downRule(2)}},
			"duplicate rule name",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			eng, err := New(tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("New = (%v, %v), want an error containing %q", eng, err, tc.want)
			}
		})
	}

	if _, err := New(Options{Writer: w, Logger: logger, Notifiers: notifiers, Rules: []Rule{downRule(1)}}); err != nil {
		t.Errorf("New with valid options: %v", err)
	}
}

func TestNotifierErrorDoesNotFailOnMetrics(t *testing.T) {
	rule := downRule(1)
	rule.Notifiers = []string{"bad", "good"}
	h := newHarness(t, []Rule{rule}, "bad", "good")
	h.rec["bad"].err = errors.New("boom")

	if err := h.feed(time.Second, pingDown("1.1.1.1")); err != nil {
		t.Fatalf("OnMetrics returned %v, want nil", err)
	}
	if h.notes("bad") != 1 || h.notes("good") != 1 {
		t.Errorf("calls: bad=%d good=%d, want 1 each: the next notifier must still run", h.notes("bad"), h.notes("good"))
	}
	if n := len(h.events()); n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
	logs := h.logs.String()
	for _, want := range []string{"level=WARN", "notifier=bad", "rule=wan-down", "boom"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log %q does not contain %q", logs, want)
		}
	}
	// Failure still counts as a notification for the cooldown.
	h.mustFeed(time.Second, pingDown("1.1.1.1"))
	if h.notes("bad") != 1 {
		t.Errorf("a failed notification was retried inside the cooldown")
	}
}

func TestWriteEventErrorPropagates(t *testing.T) {
	h := newHarness(t, []Rule{downRule(1)}, "rec")
	if err := h.st.Close(); err != nil {
		t.Fatal(err)
	}
	err := h.feed(time.Second, pingDown("1.1.1.1"))
	if err == nil || !strings.Contains(err.Error(), "write event") {
		t.Fatalf("OnMetrics = %v, want a write event error", err)
	}
	h.eng.mu.Lock()
	id := h.eng.state["wan-down"].OpenEventID
	h.eng.mu.Unlock()
	if id != 0 {
		t.Errorf("OpenEventID = %d after a failed write, want 0", id)
	}
	if h.notes("rec") != 0 {
		t.Error("notified about an event that was not stored")
	}
}

func TestCloseEndsOpenEventsAndIsIdempotent(t *testing.T) {
	h := newHarness(t, []Rule{downRule(1), latencyRule()}, "rec")
	h.mustFeed(time.Second, pingDown("1.1.1.1"))
	h.clock.Advance(time.Minute)

	if err := h.eng.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	evs := h.events()
	if len(evs) != 1 || evs[0].EndedAt == nil || !evs[0].EndedAt.Equal(h.clock.Now()) {
		t.Fatalf("events after Close = %+v, want one closed at the clock", evs)
	}
	h.eng.mu.Lock()
	for name, st := range h.eng.state {
		if !reflect.DeepEqual(*st, *newRuleState()) {
			t.Errorf("state of %s not reset: %+v", name, *st)
		}
	}
	h.eng.mu.Unlock()
	if !strings.Contains(h.logs.String(), "open_events_closed=1") {
		t.Errorf("Close did not log the count: %q", h.logs.String())
	}

	h.logs.Reset()
	if err := h.eng.Close(context.Background()); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if h.logs.Len() != 0 {
		t.Errorf("second Close logged %q, want nothing", h.logs.String())
	}
	if err := h.feed(time.Second, pingDown("1.1.1.1")); !errors.Is(err, ErrClosed) {
		t.Errorf("OnMetrics after Close = %v, want ErrClosed", err)
	}
}

func deviceNewRule() Rule {
	return Rule{
		Name: "new-device", Type: RuleDeviceNew, Severity: domain.SeverityWarning,
		Cooldown: 15 * time.Minute, Notifiers: []string{"rec"},
	}
}

func appearedEvent(h *harness, mac string) domain.Event {
	return domain.Event{
		Type: "device_appeared", Severity: domain.SeverityInfo, StartedAt: h.clock.Now(),
		Labels:  domain.Labels{"mac": mac, "ip": "192.168.1.50", "iface": "eth0"},
		Payload: map[string]any{"mac": mac},
	}
}

func TestDeviceNewFiresOnAppearedWithCooldown(t *testing.T) {
	h := newHarness(t, []Rule{deviceNewRule()}, "rec")
	ctx := context.Background()
	ev := appearedEvent(h, "aa:bb:cc:dd:ee:50")

	if err := h.eng.OnEvents(ctx, []domain.Event{ev}); err != nil {
		t.Fatal(err)
	}
	if h.notes("rec") != 1 {
		t.Fatalf("notes = %d, want 1", h.notes("rec"))
	}
	if got := h.rec["rec"].all()[0]; got.Labels.Get("mac") != "aa:bb:cc:dd:ee:50" {
		t.Errorf("notified event = %+v, want the appeared event", got)
	}
	if n := len(h.events()); n != 0 {
		t.Errorf("store events = %d, OnEvents must not write events", n)
	}

	// Inside the cooldown a second appeared event is not notified.
	h.clock.Advance(time.Minute)
	if err := h.eng.OnEvents(ctx, []domain.Event{appearedEvent(h, "aa:bb:cc:dd:ee:51")}); err != nil {
		t.Fatal(err)
	}
	if h.notes("rec") != 1 {
		t.Errorf("notes inside cooldown = %d, want 1", h.notes("rec"))
	}

	// After the cooldown it notifies again.
	h.clock.Advance(15 * time.Minute)
	if err := h.eng.OnEvents(ctx, []domain.Event{appearedEvent(h, "aa:bb:cc:dd:ee:52")}); err != nil {
		t.Fatal(err)
	}
	if h.notes("rec") != 2 {
		t.Errorf("notes after cooldown = %d, want 2", h.notes("rec"))
	}
}

func TestDeviceNewIgnoresOtherEvents(t *testing.T) {
	h := newHarness(t, []Rule{deviceNewRule()}, "rec")
	ev := appearedEvent(h, "aa:bb:cc:dd:ee:50")
	ev.Type = "device_disappeared"
	if err := h.eng.OnEvents(context.Background(), []domain.Event{ev}); err != nil {
		t.Fatal(err)
	}
	if h.notes("rec") != 0 {
		t.Errorf("notes = %d, want 0 for device_disappeared", h.notes("rec"))
	}
}

func TestDeviceNewSkippedInOnMetrics(t *testing.T) {
	h := newHarness(t, []Rule{deviceNewRule(), downRule(1)}, "rec")
	lanMetric := metric("lan", "device_present", domain.Labels{"mac": "aa:bb:cc:dd:ee:50"}, 1)
	h.mustFeed(time.Second, lanMetric, pingDown("1.1.1.1"))
	if h.notes("rec") != 1 {
		t.Fatalf("notes = %d, want 1 from the internet_down rule only", h.notes("rec"))
	}
	if n := len(h.events()); n != 1 {
		t.Fatalf("events = %d, want only the internet_down event", n)
	}
	if !strings.Contains(h.logs.String(), "skipping device_new rule in OnMetrics") {
		t.Errorf("logs = %q, want the one-time skip message", h.logs.String())
	}
}

func TestDeviceNewNotifierErrorStillCountsForCooldown(t *testing.T) {
	h := newHarness(t, []Rule{deviceNewRule()}, "rec")
	h.rec["rec"].err = errors.New("boom")
	ctx := context.Background()

	if err := h.eng.OnEvents(ctx, []domain.Event{appearedEvent(h, "aa:bb:cc:dd:ee:50")}); err != nil {
		t.Fatalf("OnEvents = %v, want nil despite the notifier error", err)
	}
	if h.notes("rec") != 1 {
		t.Fatalf("attempts = %d, want 1", h.notes("rec"))
	}
	h.clock.Advance(time.Minute)
	if err := h.eng.OnEvents(ctx, []domain.Event{appearedEvent(h, "aa:bb:cc:dd:ee:51")}); err != nil {
		t.Fatal(err)
	}
	if h.notes("rec") != 1 {
		t.Errorf("attempts inside cooldown = %d, want 1 (failure counts as notified)", h.notes("rec"))
	}
}

func TestConcurrentOnMetrics(t *testing.T) {
	rule := downRule(5)
	rule.Cooldown = time.Hour
	h := newHarness(t, []Rule{rule, dnsRule(5), latencyRule()}, "rec")

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				err := h.feed(time.Millisecond, pingDown("1.1.1.1"), dnsOK("example.com", "", 0), pingRTT("8.8.8.8", 5))
				if err != nil {
					t.Errorf("OnMetrics: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	evs := h.events()
	if len(evs) != 2 {
		t.Fatalf("events = %d, want 2 (one per firing rule, never duplicated)", len(evs))
	}
	if got := h.notes("rec"); got != 2 {
		t.Errorf("notifications = %d, want 2", got)
	}
}
