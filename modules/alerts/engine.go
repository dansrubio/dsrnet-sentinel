// modules/alerts/engine.go
// Alert engine: evaluates rules against metric batches, opens and closes events, and notifies.
// Used by modules/cmd/sentineld, which wires it into the daemon; depends on modules/domain and modules/store.

// Package alerts turns metrics into alert events.
//
// The Engine receives every batch of metrics the daemon writes, evaluates its
// rules against the ping and dns metrics in it, keeps one event in the store
// per firing episode, and sends notifications through Notifier values. It does
// no I/O of its own besides the store Writer and the notifiers it is given.
package alerts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// ErrClosed is returned by OnMetrics and OnEvents after Close.
var ErrClosed = errors.New("alerts: engine closed")

// Sources and metric names the engine reads. They are produced by modules/probe.
const (
	sourcePing = "ping"
	sourceDNS  = "dns"

	metricOK       = "ok"
	metricRTT      = "rtt_ms"
	metricLoss     = "loss_percent"
	labelTarget    = "target"
	labelHost      = "host"
	labelRule      = "rule"
	totalLossLimit = 100.0

	// Event type the device_new rules react to, produced by modules/devices.
	eventDeviceAppeared = "device_appeared"
)

// Options configures an Engine.
type Options struct {
	Rules     []Rule
	Writer    *store.Writer       // required
	Reader    *store.Reader       // optional; reserved, not used in this phase
	Notifiers map[string]Notifier // name -> implementation
	Logger    *slog.Logger        // required
	Clock     func() time.Time    // default time.Now
}

// Engine evaluates alert rules. Create it with New. All methods are safe for
// concurrent use.
//
// Behavior of a rule:
//
//   - The condition is evaluated once per batch that has a sample for the rule's
//     target or host. A batch without one leaves the rule untouched: an unknown
//     result neither fires nor clears.
//   - Count-based rules (internet_down, dns_failure) fire after FailureThreshold
//     consecutive evaluations in which the condition held. The duration-based
//     rule (high_latency) fires once the condition has held continuously for
//     Duration.
//   - Firing opens one event in the store. The event stays open for the whole
//     episode and is closed as soon as an evaluation finds the condition false.
//   - The cooldown gates notifications only, never events. A notification is
//     sent when the event opens and, while the rule keeps firing, again each
//     time the cooldown has elapsed since the last one (a reminder, marked
//     "reminder": true in the payload). A new episode that starts within the
//     cooldown of the last notification is stored but not notified, so a rule
//     that flaps cannot notify more often than its cooldown.
//   - LastNotified is set whether or not the notifiers succeeded: delivery is
//     best effort, failures are logged at warn and never returned.
//
// A ping is down when its "ok" metric is 0 or its loss is 100%; the probe
// sampler does not emit "ok" for a ping that got an answer. For several
// "ok" values of one target in a batch (a host asked through two resolvers),
// the worst one counts.
//
// The engine holds its lock while it writes to the store and calls notifiers,
// so batches from different goroutines are evaluated one after the other.
type Engine struct {
	opts   Options
	mu     sync.Mutex
	state  map[string]*ruleState // keyed by rule.Name
	closed bool
	// deviceNewSkipLogged guards the one-time debug log when OnMetrics skips
	// a device_new rule. Guarded by mu.
	deviceNewSkipLogged bool
}

// New checks the options and returns an Engine. It fails on an invalid rule, a
// duplicate rule name, a rule that names a notifier that is not in
// Options.Notifiers, or a missing Writer or Logger.
func New(opts Options) (*Engine, error) {
	if opts.Writer == nil {
		return nil, errors.New("alerts: writer is required")
	}
	if opts.Logger == nil {
		return nil, errors.New("alerts: logger is required")
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	opts.Rules = slices.Clone(opts.Rules)
	opts.Notifiers = maps.Clone(opts.Notifiers)

	state := make(map[string]*ruleState, len(opts.Rules))
	for _, r := range opts.Rules {
		if err := r.Validate(); err != nil {
			return nil, err
		}
		if _, dup := state[r.Name]; dup {
			return nil, fmt.Errorf("alerts: rule %s: duplicate rule name", r.Name)
		}
		for _, name := range r.Notifiers {
			if n, ok := opts.Notifiers[name]; !ok || n == nil {
				return nil, fmt.Errorf("alerts: rule %s: unknown notifier %q", r.Name, name)
			}
		}
		state[r.Name] = newRuleState()
	}
	return &Engine{opts: opts, state: state}, nil
}

// series is what one batch says about one target or host.
type series struct {
	okSeen  bool
	ok      float64 // the lowest "ok" seen
	hasRTT  bool
	rtt     float64
	hasLoss bool
	loss    float64
}

// failed reports whether the probe of the series failed.
func (s *series) failed() bool {
	return (s.okSeen && s.ok == 0) || (s.hasLoss && s.loss >= totalLossLimit)
}

type seriesKey struct{ source, id string }

// batchIndex holds the series of a batch by source and target or host.
type batchIndex struct {
	series  map[seriesKey]*series
	sources map[string]bool
}

func indexMetrics(metrics []domain.Metric) batchIndex {
	idx := batchIndex{series: make(map[seriesKey]*series), sources: make(map[string]bool)}
	for _, m := range metrics {
		var id string
		switch m.Source {
		case sourcePing:
			id = m.Labels.Get(labelTarget)
		case sourceDNS:
			id = m.Labels.Get(labelHost)
		default:
			continue
		}
		idx.sources[m.Source] = true
		if id == "" {
			continue
		}
		key := seriesKey{m.Source, id}
		s := idx.series[key]
		if s == nil {
			s = &series{}
			idx.series[key] = s
		}
		switch m.Metric {
		case metricOK:
			if !s.okSeen || m.Value < s.ok {
				s.ok = m.Value
			}
			s.okSeen = true
		case metricRTT:
			s.rtt, s.hasRTT = m.Value, true
		case metricLoss:
			s.loss, s.hasLoss = m.Value, true
		}
	}
	return idx
}

// observation is the result of evaluating a rule against a batch.
type observation struct {
	known    bool
	met      bool
	observed float64 // the measured value: round trip time for high_latency
}

func (idx batchIndex) observe(r Rule) (obs observation, source string) {
	switch r.Type {
	case RuleInternetDown:
		source = sourcePing
		if s := idx.series[seriesKey{source, r.Target}]; s != nil {
			obs = observation{known: true, met: s.failed()}
		}
	case RuleDNSFailure:
		source = sourceDNS
		if s := idx.series[seriesKey{source, r.Host}]; s != nil {
			obs = observation{known: true, met: s.failed()}
		}
	case RuleHighLatency:
		source = sourcePing
		// Without a round trip time (a failed ping) there is nothing to judge.
		if s := idx.series[seriesKey{source, r.Target}]; s != nil && s.hasRTT && !s.failed() {
			obs = observation{known: true, met: s.rtt > float64(r.ThresholdMS), observed: s.rtt}
		}
	}
	return obs, source
}

// OnMetrics evaluates every rule against metrics. It returns an error only
// when the store fails (opening or closing an event); notifier errors are
// logged. A failing rule does not stop the others: their errors are joined.
func (e *Engine) OnMetrics(ctx context.Context, metrics []domain.Metric) error {
	idx := indexMetrics(metrics)

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return ErrClosed
	}
	now := e.opts.Clock().UTC()

	var errs []error
	for _, r := range e.opts.Rules {
		if r.Type == RuleDeviceNew {
			// device_new rules are event-driven (see OnEvents), never metric-driven.
			if !e.deviceNewSkipLogged {
				e.deviceNewSkipLogged = true
				e.opts.Logger.Debug("skipping device_new rule in OnMetrics; use OnEvents",
					"rule", r.Name)
			}
			continue
		}
		obs, source := idx.observe(r)
		if !obs.known {
			if idx.sources[source] {
				e.opts.Logger.Debug("alert rule has no usable sample in this batch", "rule", r.Name)
			}
			continue
		}
		if err := e.evaluate(ctx, r, e.state[r.Name], obs, now); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// OnEvents notifies the device_new rules about events. Every
// "device_appeared" event is sent to every device_new rule, subject to the
// rule's Cooldown (per rule, not per device: the cooldown clock is shared by
// all devices). Other event types are ignored. No event is written to the
// store here: the caller already stored the device event itself. Notifier
// failures are logged and never returned; the only error is ErrClosed after
// Close.
//
// Limitation: cooldown state is in memory only. Nothing about which devices
// were already announced is persisted, so after a restart the next new device
// notifies again even if it was seen before shutdown.
func (e *Engine) OnEvents(ctx context.Context, events []domain.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return ErrClosed
	}
	now := e.opts.Clock().UTC()
	for _, ev := range events {
		if ev.Type != eventDeviceAppeared {
			continue
		}
		for _, r := range e.opts.Rules {
			if r.Type != RuleDeviceNew {
				continue
			}
			e.notify(ctx, r, e.state[r.Name], ev, now)
		}
	}
	return nil
}

// evaluate applies one observation to the state of a rule. e.mu must be held.
func (e *Engine) evaluate(ctx context.Context, r Rule, st *ruleState, obs observation, now time.Time) error {
	if !obs.met {
		return e.clear(ctx, r, st, now)
	}

	st.FailureCount++
	if r.durationBased() && st.FirstMetAt.IsZero() {
		st.FirstMetAt = now
	}
	if !firing(r, st, now) {
		return nil
	}
	observed := obs.observed
	if !r.durationBased() {
		observed = float64(st.FailureCount)
	}

	if st.OpenEventID == 0 {
		ev, err := e.open(ctx, r, now, observed)
		if err != nil {
			return err // the count stays, so the next batch tries again
		}
		st.OpenEventID, st.OpenEvent = ev.ID, ev
		e.notify(ctx, r, st, ev, now)
		return nil
	}
	e.notify(ctx, r, st, reminder(st.OpenEvent, observed), now)
	return nil
}

func firing(r Rule, st *ruleState, now time.Time) bool {
	if r.durationBased() {
		return now.Sub(st.FirstMetAt) >= r.Duration
	}
	return st.FailureCount >= r.FailureThreshold
}

// open writes the event of a new firing episode and returns it with its ID.
func (e *Engine) open(ctx context.Context, r Rule, now time.Time, observed float64) (domain.Event, error) {
	labels := domain.Labels{labelRule: r.Name}
	payload := map[string]any{labelRule: r.Name, "observed": observed}
	switch r.Type {
	case RuleInternetDown:
		labels[labelTarget] = r.Target
		payload["threshold"] = r.FailureThreshold
	case RuleDNSFailure:
		labels[labelHost] = r.Host
		payload["threshold"] = r.FailureThreshold
	case RuleHighLatency:
		labels[labelTarget] = r.Target
		payload["threshold"] = r.ThresholdMS
		payload["duration_seconds"] = r.Duration.Seconds()
	}
	ev, err := domain.NewEvent(r.Type.String(), r.Severity, now, labels, payload)
	if err != nil {
		return domain.Event{}, fmt.Errorf("alerts: rule %s: build event: %w", r.Name, err)
	}
	id, err := e.opts.Writer.WriteEvent(ctx, ev)
	if err != nil {
		return domain.Event{}, fmt.Errorf("alerts: rule %s: write event: %w", r.Name, err)
	}
	ev.ID = id
	return ev, nil
}

// clear handles a condition that no longer holds: it closes the open event, if any.
func (e *Engine) clear(ctx context.Context, r Rule, st *ruleState, now time.Time) error {
	st.clearCondition()
	if st.OpenEventID == 0 {
		return nil
	}
	err := e.opts.Writer.CloseEvent(ctx, st.OpenEventID, now)
	if err != nil && !errors.Is(err, store.ErrNotFound) { // not found: already closed
		return fmt.Errorf("alerts: rule %s: close event %d: %w", r.Name, st.OpenEventID, err)
	}
	st.closed()
	return nil
}

// notify sends ev unless the rule is inside its cooldown. e.mu must be held.
func (e *Engine) notify(ctx context.Context, r Rule, st *ruleState, ev domain.Event, now time.Time) {
	if !st.LastNotified.IsZero() && now.Sub(st.LastNotified) < r.Cooldown {
		return
	}
	st.LastNotified = now // even if every notifier fails: see the Engine doc
	for _, name := range r.Notifiers {
		if err := e.opts.Notifiers[name].Notify(ctx, cloneEvent(ev)); err != nil {
			e.opts.Logger.Warn("alert notification failed", "rule", r.Name, "notifier", name, "error", err)
		}
	}
}

// reminder returns the open event as it is sent again while the rule keeps firing.
func reminder(ev domain.Event, observed float64) domain.Event {
	out := cloneEvent(ev)
	out.Payload["observed"] = observed
	out.Payload["reminder"] = true
	return out
}

func cloneEvent(ev domain.Event) domain.Event {
	out := ev
	out.Labels = ev.Labels.Clone()
	out.Payload = maps.Clone(ev.Payload)
	if out.Payload == nil {
		out.Payload = map[string]any{}
	}
	return out
}

// Close ends every event that is still open, with the current time, and
// resets the state of all rules. It is idempotent: later calls do nothing.
// After Close, OnMetrics returns ErrClosed. The error joins the failures to
// close an event; the engine is closed either way.
func (e *Engine) Close(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	now := e.opts.Clock().UTC()

	var (
		errs   []error
		closed int
	)
	for _, r := range e.opts.Rules {
		st := e.state[r.Name]
		if st.OpenEventID != 0 {
			err := e.opts.Writer.CloseEvent(ctx, st.OpenEventID, now)
			switch {
			case err == nil:
				closed++
			case !errors.Is(err, store.ErrNotFound):
				errs = append(errs, fmt.Errorf("alerts: rule %s: close event %d: %w", r.Name, st.OpenEventID, err))
			}
		}
		e.state[r.Name] = newRuleState()
	}
	e.opts.Logger.Info("alert engine closed", "open_events_closed", closed)
	return errors.Join(errs...)
}
