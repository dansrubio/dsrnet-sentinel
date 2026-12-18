// modules/netdev/sampler.go
// Sampler that turns interface byte counters into traffic metrics.
// Used by the daemon (phase 4); depends on modules/domain and modules/platform.

// Package netdev samples the traffic of the network interfaces.
//
// Interfaces that carry no real traffic of the host are ignored. By default
// these are the exact name "lo" and the names that start with "docker",
// "veth", "br-", "wg", "tailscale", "tun", "tap", "virbr", "cni", "flannel",
// "calico" or "dummy". WithExclude and WithExcludePrefixes add to this list;
// nothing removes a default.
package netdev

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// sourceIface is the Source of every metric of this package.
const sourceIface = "iface"

var (
	defaultExclude         = []string{"lo"}
	defaultExcludePrefixes = []string{
		"docker", "veth", "br-", "wg", "tailscale", "tun", "tap", "virbr",
		"cni", "flannel", "calico", "dummy",
	}
)

// Sampler converts cumulative counters into metrics and per-second rates.
//
// It keeps the previous reading, so it is stateful. It is not safe for
// concurrent calls to Sample; call it from one goroutine, such as the daemon loop.
type Sampler struct {
	counters        platform.NetCounters
	excludeExact    map[string]struct{}
	excludePrefixes []string
	now             func() time.Time
	prev            map[string]domain.Counters
	prevTime        time.Time
}

// Option configures a Sampler.
type Option func(*Sampler)

// WithExclude ignores the interfaces with exactly these names, in addition to
// the defaults.
func WithExclude(names ...string) Option {
	return func(s *Sampler) {
		for _, n := range names {
			s.excludeExact[n] = struct{}{}
		}
	}
}

// WithExcludePrefixes ignores the interfaces whose name starts with any of
// these prefixes, in addition to the defaults.
func WithExcludePrefixes(prefixes ...string) Option {
	return func(s *Sampler) { s.excludePrefixes = append(s.excludePrefixes, prefixes...) }
}

// WithClock replaces time.Now, which makes the rates deterministic in tests.
func WithClock(now func() time.Time) Option {
	return func(s *Sampler) { s.now = now }
}

// NewSampler returns a Sampler that reads counters.
func NewSampler(counters platform.NetCounters, opts ...Option) *Sampler {
	s := &Sampler{
		counters:        counters,
		excludeExact:    make(map[string]struct{}),
		excludePrefixes: slices.Clone(defaultExcludePrefixes),
		now:             time.Now,
		prev:            make(map[string]domain.Counters),
	}
	for _, name := range defaultExclude {
		s.excludeExact[name] = struct{}{}
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Sampler) excluded(iface string) bool {
	if _, ok := s.excludeExact[iface]; ok {
		return true
	}
	return slices.ContainsFunc(s.excludePrefixes, func(p string) bool {
		return strings.HasPrefix(iface, p)
	})
}

// Sample reads the counters and returns, for every interface that is not
// excluded, the metrics rx_bytes and tx_bytes (cumulative) and, from the
// second call on, rx_rate and tx_rate in bytes per second. All have Source
// "iface" and the label "iface". The result is ordered by interface name.
//
// The first call has nothing to compare with, so it returns only the
// cumulative metrics. A rate is skipped for an interface that is new, whose
// counter went back (for example after the interface was restarted), or when
// the clock did not advance.
//
// If the counters cannot be read, Sample returns the error and no metrics; the
// previous reading is kept.
func (s *Sampler) Sample(ctx context.Context) ([]domain.Metric, error) {
	readings, err := s.counters.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("sample traffic: %w", err)
	}

	now := s.now().UTC()
	dt := now.Sub(s.prevTime)
	haveTime := !s.prevTime.IsZero() && dt > 0

	next := make(map[string]domain.Counters, len(readings))
	var metrics []domain.Metric
	for _, iface := range sortedNames(readings) {
		if s.excluded(iface) {
			continue
		}
		cur := readings[iface]
		next[iface] = cur

		add := func(name string, value float64) {
			metrics = append(metrics, domain.Metric{
				Timestamp: now,
				Source:    sourceIface,
				Metric:    name,
				Labels:    domain.Labels{"iface": iface},
				Value:     value,
			})
		}
		add("rx_bytes", float64(cur.RxBytes))
		add("tx_bytes", float64(cur.TxBytes))

		prev, seen := s.prev[iface]
		if !seen || !haveTime {
			continue
		}
		if cur.RxBytes >= prev.RxBytes {
			add("rx_rate", float64(cur.RxBytes-prev.RxBytes)/dt.Seconds())
		}
		if cur.TxBytes >= prev.TxBytes {
			add("tx_rate", float64(cur.TxBytes-prev.TxBytes)/dt.Seconds())
		}
	}

	s.prev, s.prevTime = next, now
	return metrics, nil
}

// sortedNames returns the interface names of readings in ascending order.
func sortedNames(readings map[string]domain.Counters) []string {
	names := make([]string, 0, len(readings))
	for name := range readings {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
