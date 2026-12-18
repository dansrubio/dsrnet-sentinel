// modules/probe/sampler.go
// Sampler that runs ping, DNS and HTTP probes and turns their results into metrics.
// Used by the daemon (phase 4); depends on modules/domain and modules/platform.

// Package probe samples the connectivity of the host with active probes.
package probe

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// Kinds of target.
const (
	KindPing = "ping"
	KindDNS  = "dns"
	KindHTTP = "http"
)

const defaultMaxConcurrency = 4

// Target is one thing to probe.
type Target struct {
	Kind     string // "ping", "dns" or "http"
	Address  string // host for ping and dns; URL for http
	Resolver string // optional, only for "dns"
	Count    int    // ping count; 3 when not positive
}

// Sampler runs its targets and returns metrics. It keeps no state between
// calls and is safe for concurrent use as long as the probes are.
type Sampler struct {
	icmp    platform.ICMPSender
	dns     platform.DNSResolver
	http    platform.HTTPProber
	targets []Target
	now     func() time.Time
	maxConc int
}

// Option configures a Sampler.
type Option func(*Sampler)

// WithClock replaces time.Now, which makes timestamps deterministic in tests.
func WithClock(now func() time.Time) Option {
	return func(s *Sampler) { s.now = now }
}

// WithMaxConcurrency sets how many probes run at once. The default is 4;
// values below 1 are ignored.
func WithMaxConcurrency(n int) Option {
	return func(s *Sampler) {
		if n >= 1 {
			s.maxConc = n
		}
	}
}

// NewSampler checks the targets and returns a Sampler. It fails if a target has
// an unknown Kind or an empty Address. A probe may be nil only when no target
// needs it.
func NewSampler(icmp platform.ICMPSender, dns platform.DNSResolver, http platform.HTTPProber,
	targets []Target, opts ...Option) (*Sampler, error) {
	s := &Sampler{
		icmp:    icmp,
		dns:     dns,
		http:    http,
		targets: slices.Clone(targets),
		now:     time.Now,
		maxConc: defaultMaxConcurrency,
	}
	for _, opt := range opts {
		opt(s)
	}
	for i, t := range s.targets {
		if err := s.validate(t); err != nil {
			return nil, fmt.Errorf("target %d (%s %q): %w", i, t.Kind, t.Address, err)
		}
	}
	return s, nil
}

func (s *Sampler) validate(t Target) error {
	if strings.TrimSpace(t.Address) == "" {
		return errors.New("empty address")
	}
	switch t.Kind {
	case KindPing:
		if s.icmp == nil {
			return errors.New("no ICMP sender")
		}
	case KindDNS:
		if s.dns == nil {
			return errors.New("no DNS resolver")
		}
	case KindHTTP:
		if s.http == nil {
			return errors.New("no HTTP prober")
		}
	default:
		return fmt.Errorf("unknown kind %q", t.Kind)
	}
	return nil
}

// Sample probes every target, at most maxConc at a time, and returns the metrics.
//
// For a ping that answers: rtt_ms (mean), loss_percent and jitter_ms. For a DNS
// lookup: duration_ms and ok. For an HTTP check: duration_ms, status and ok. A
// probe that fails produces only "ok" with value 0; its error is not part of the
// metrics. A failing target never stops the others.
//
// If ctx ends, no new probe is started, probes that did not finish add nothing,
// and Sample returns what it has together with ctx.Err().
//
// All metrics share one UTC timestamp, taken when Sample starts. They are
// sorted by Source, then Metric, then labels written as sorted "key=value"
// pairs, so the order does not depend on which probe finished first.
func (s *Sampler) Sample(ctx context.Context) ([]domain.Metric, error) {
	ts := s.now().UTC()

	var (
		mu      sync.Mutex
		metrics []domain.Metric
		wg      sync.WaitGroup
		sem     = make(chan struct{}, s.maxConc)
	)

launch:
	for _, t := range s.targets {
		// select picks at random when both cases are ready, so check ctx first.
		if ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
			break launch
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			out := s.probe(ctx, ts, t)
			if ctx.Err() != nil {
				return // the failure came from the cancel, not from the target
			}
			mu.Lock()
			metrics = append(metrics, out...)
			mu.Unlock()
		}()
	}
	wg.Wait()

	slices.SortFunc(metrics, compareMetrics)
	return metrics, ctx.Err()
}

// probe runs one target and returns its metrics.
func (s *Sampler) probe(ctx context.Context, ts time.Time, t Target) []domain.Metric {
	m := func(source, name string, labels domain.Labels, value float64) domain.Metric {
		return domain.Metric{Timestamp: ts, Source: source, Metric: name, Labels: labels, Value: value}
	}

	switch t.Kind {
	case KindPing:
		stats, err := s.icmp.Ping(ctx, t.Address, t.Count)
		if err != nil {
			return []domain.Metric{m("ping", "ok", domain.Labels{"target": t.Address}, 0)}
		}
		return []domain.Metric{
			m("ping", "rtt_ms", domain.Labels{"target": t.Address, "method": stats.Method}, millis(stats.RTTMean)),
			m("ping", "loss_percent", domain.Labels{"target": t.Address}, stats.LossPercent),
			m("ping", "jitter_ms", domain.Labels{"target": t.Address}, millis(stats.Jitter)),
		}
	case KindDNS:
		labels := func() domain.Labels { return domain.Labels{"host": t.Address, "resolver": t.Resolver} }
		res, err := s.dns.Lookup(ctx, t.Address, t.Resolver)
		if err != nil {
			return []domain.Metric{m("dns", "ok", labels(), 0)}
		}
		return []domain.Metric{
			m("dns", "duration_ms", labels(), millis(res.Duration)),
			m("dns", "ok", labels(), boolToFloat(res.OK)),
		}
	case KindHTTP:
		labels := func() domain.Labels { return domain.Labels{"url": t.Address} }
		res, err := s.http.Probe(ctx, t.Address)
		if err != nil {
			return []domain.Metric{m("http", "ok", labels(), 0)}
		}
		return []domain.Metric{
			m("http", "duration_ms", labels(), millis(res.Duration)),
			m("http", "status", labels(), float64(res.Status)),
			m("http", "ok", labels(), boolToFloat(res.OK)),
		}
	}
	return nil // unreachable: NewSampler rejects other kinds
}

// millis converts d to fractional milliseconds, so sub-millisecond round trips
// on a LAN are not rounded down to zero.
func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func boolToFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func compareMetrics(a, b domain.Metric) int {
	return cmp.Or(
		cmp.Compare(a.Source, b.Source),
		cmp.Compare(a.Metric, b.Metric),
		cmp.Compare(canonicalLabels(a.Labels), canonicalLabels(b.Labels)),
	)
}

// canonicalLabels writes labels as "k1=v1,k2=v2" with the keys sorted.
func canonicalLabels(l domain.Labels) string {
	keys := make([]string, 0, len(l))
	for k := range l {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k + "=" + l[k])
	}
	return b.String()
}
