// modules/stats/stats.go
// Historical statistics: minute/hour/day buckets, breakdowns, peaks and probe summaries.
// Used by the GUI and the CSV/JSON exporters; depends on modules/domain, modules/store and the standard library.

// Package stats builds historical snapshots from the store: traffic and probe
// history in minute, hour or day buckets, per-interface and per-destination
// breakdowns, event counts and peaks. It performs no I/O beyond the reader and
// keeps no state.
package stats

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// maxBuckets bounds the number of buckets of one snapshot.
const maxBuckets = 1000

// Granularity is the size of the history buckets.
type Granularity string

// Supported granularities.
const (
	Minute Granularity = "minute"
	Hour   Granularity = "hour"
	Day    Granularity = "day"
)

// Valid reports whether g is Minute, Hour or Day.
func (g Granularity) Valid() bool { return g == Minute || g == Hour || g == Day }

// Duration returns the length of one bucket of g, or 0 when g is invalid.
func (g Granularity) Duration() time.Duration {
	switch g {
	case Minute:
		return time.Minute
	case Hour:
		return time.Hour
	case Day:
		return 24 * time.Hour
	default:
		return 0
	}
}

// Reader is the subset of *store.Reader used by Compute.
type Reader interface {
	MetricBuckets(ctx context.Context, q store.MetricBucketQuery) ([]store.MetricBucket, error)
	MetricGroups(ctx context.Context, q store.MetricGroupQuery) ([]store.MetricGroup, error)
	CounterBuckets(ctx context.Context, q store.CounterBucketQuery) ([]store.CounterBucket, error)
	ExtremeMetric(ctx context.Context, q store.MetricExtremeQuery) (domain.Metric, bool, error)
	Events(ctx context.Context, f store.EventFilter) ([]domain.Event, error)
}

// Request describes the window to summarize.
type Request struct {
	Granularity Granularity
	From        time.Time
	To          time.Time
	Now         time.Time // decides Bucket.Complete; default time.Now
}

// Bucket is the summary of one interval.
type Bucket struct {
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Complete    bool      `json:"complete"`
	RxBytes     uint64    `json:"rx_bytes"`
	TxBytes     uint64    `json:"tx_bytes"`
	RxRateAvg   float64   `json:"rx_rate_avg"`
	RxRateMax   float64   `json:"rx_rate_max"`
	TxRateAvg   float64   `json:"tx_rate_avg"`
	TxRateMax   float64   `json:"tx_rate_max"`
	PingSamples int64     `json:"ping_samples"`
	PingOK      int64     `json:"ping_ok"`
	PingAvgMS   float64   `json:"ping_avg_ms"`
	PingMaxMS   float64   `json:"ping_max_ms"`
	PingMaxLoss float64   `json:"ping_max_loss_percent"`
	DNSSamples  int64     `json:"dns_samples"`
	DNSOK       int64     `json:"dns_ok"`
	DNSAvgMS    float64   `json:"dns_avg_ms"`
	DNSMaxMS    float64   `json:"dns_max_ms"`
	HTTPSamples int64     `json:"http_samples"`
	HTTPOK      int64     `json:"http_ok"`
	HTTPAvgMS   float64   `json:"http_avg_ms"`
	HTTPMaxMS   float64   `json:"http_max_ms"`
	Events      int       `json:"events"`
}

// InterfaceStat is the whole-window traffic of one interface.
type InterfaceStat struct {
	Name      string  `json:"name"`
	RxBytes   uint64  `json:"rx_bytes"`
	TxBytes   uint64  `json:"tx_bytes"`
	RxRateAvg float64 `json:"rx_rate_avg"`
	RxRateMax float64 `json:"rx_rate_max"`
	TxRateAvg float64 `json:"tx_rate_avg"`
	TxRateMax float64 `json:"tx_rate_max"`
}

// Destination is the whole-window result of one probe target, host or URL.
type Destination struct {
	Protocol       string  `json:"protocol"`
	Target         string  `json:"target"`
	Samples        int64   `json:"samples"`
	OK             int64   `json:"ok"`
	SuccessPercent float64 `json:"success_percent"`
	AvgMS          float64 `json:"avg_ms"`
	MaxMS          float64 `json:"max_ms"`
	LossAvgPercent float64 `json:"loss_avg_percent,omitempty"`
	LossMaxPercent float64 `json:"loss_max_percent,omitempty"`
}

// ProtocolStat is the whole-window summary of one probe protocol.
type ProtocolStat struct {
	Protocol       string  `json:"protocol"`
	Samples        int64   `json:"samples"`
	OK             int64   `json:"ok"`
	SuccessPercent float64 `json:"success_percent"`
	AvgMS          float64 `json:"avg_ms"`
	MaxMS          float64 `json:"max_ms"`
}

// EventStat counts the events of one type and severity.
type EventStat struct {
	Type     string `json:"type"`
	Severity string `json:"severity"`
	Count    int    `json:"count"`
}

// Peak is the extreme sample of one metric.
type Peak struct {
	Value   float64   `json:"value"`
	At      time.Time `json:"at"`
	Subject string    `json:"subject,omitempty"`
}

// BucketPeak is the bucket with the largest value of one measure.
type BucketPeak struct {
	Start time.Time `json:"start"`
	Value uint64    `json:"value"`
}

// Peaks holds the extremes of the window. Missing peaks are nil.
type Peaks struct {
	RxRate        *Peak       `json:"rx_rate,omitempty"`
	TxRate        *Peak       `json:"tx_rate,omitempty"`
	PingRTT       *Peak       `json:"ping_rtt_ms,omitempty"`
	PingLoss      *Peak       `json:"ping_loss_percent,omitempty"`
	DNSDuration   *Peak       `json:"dns_duration_ms,omitempty"`
	HTTPDuration  *Peak       `json:"http_duration_ms,omitempty"`
	BusiestBucket *BucketPeak `json:"busiest_bucket,omitempty"`
	MostEvents    *BucketPeak `json:"most_events_bucket,omitempty"`
}

// Snapshot is the complete historical summary of a window. Slices are never nil.
type Snapshot struct {
	GeneratedAt  time.Time       `json:"generated_at"`
	Granularity  Granularity     `json:"granularity"`
	From         time.Time       `json:"from"`
	To           time.Time       `json:"to"`
	TotalRxBytes uint64          `json:"total_rx_bytes"`
	TotalTxBytes uint64          `json:"total_tx_bytes"`
	TotalEvents  int             `json:"total_events"`
	Buckets      []Bucket        `json:"buckets"`
	Interfaces   []InterfaceStat `json:"interfaces"`
	Destinations []Destination   `json:"destinations"`
	Protocols    []ProtocolStat  `json:"protocols"`
	Events       []EventStat     `json:"events"`
	Peaks        Peaks           `json:"peaks"`
}

// Empty reports whether s has no traffic, probe samples or events in its
// window. A snapshot of an empty store is empty.
func (s Snapshot) Empty() bool {
	if s.TotalRxBytes > 0 || s.TotalTxBytes > 0 || s.TotalEvents > 0 {
		return false
	}
	if len(s.Interfaces) > 0 || len(s.Destinations) > 0 || len(s.Protocols) > 0 || len(s.Events) > 0 {
		return false
	}
	for _, b := range s.Buckets {
		if b.RxRateMax > 0 || b.TxRateMax > 0 ||
			b.PingSamples > 0 || b.DNSSamples > 0 || b.HTTPSamples > 0 {
			return false
		}
	}
	return true
}

type probeSpec struct {
	source, okMetric, durationMetric string
}

var probeSpecs = []probeSpec{
	{"ping", "ok", "rtt_ms"},
	{"dns", "ok", "duration_ms"},
	{"http", "ok", "duration_ms"},
}

// Compute reads the store and returns the statistics of req. The window is
// rounded outwards to whole buckets: From is floored and To is ceiled. A
// window without samples returns zero values and empty slices, not an error.
func Compute(ctx context.Context, reader Reader, req Request) (Snapshot, error) {
	if reader == nil {
		return Snapshot{}, errors.New("stats: nil reader")
	}
	if !req.Granularity.Valid() {
		return Snapshot{}, fmt.Errorf("stats: invalid granularity %q", req.Granularity)
	}
	if req.From.IsZero() || req.To.IsZero() {
		return Snapshot{}, errors.New("stats: from and to are required")
	}
	size := req.Granularity.Duration()
	from := domain.Bucket(req.From, size)
	to := req.To.UTC()
	if !to.Equal(domain.Bucket(to, size)) {
		to = domain.Bucket(to, size).Add(size)
	}
	if !from.Before(to) {
		return Snapshot{}, errors.New("stats: range must be positive")
	}
	count := int64(to.Sub(from) / size)
	if count > maxBuckets {
		return Snapshot{}, fmt.Errorf("stats: range has %d buckets, maximum is %d", count, maxBuckets)
	}
	now := req.Now.UTC()
	if req.Now.IsZero() {
		now = time.Now().UTC()
	}
	snap := Snapshot{
		GeneratedAt:  now,
		Granularity:  req.Granularity,
		From:         from,
		To:           to,
		Buckets:      make([]Bucket, count),
		Interfaces:   []InterfaceStat{},
		Destinations: []Destination{},
		Protocols:    []ProtocolStat{},
		Events:       []EventStat{},
	}
	for i := range snap.Buckets {
		start := from.Add(time.Duration(i) * size)
		end := start.Add(size)
		snap.Buckets[i] = Bucket{Start: start, End: end, Complete: !end.After(now)}
	}

	if err := snap.addTraffic(ctx, reader); err != nil {
		return Snapshot{}, err
	}
	if err := snap.addProbes(ctx, reader); err != nil {
		return Snapshot{}, err
	}
	if err := snap.addProtocols(ctx, reader); err != nil {
		return Snapshot{}, err
	}
	if err := snap.addDestinations(ctx, reader); err != nil {
		return Snapshot{}, err
	}
	if err := snap.addEvents(ctx, reader); err != nil {
		return Snapshot{}, err
	}
	if err := snap.addPeaks(ctx, reader); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// bucketIndex maps a timestamp or bucket start to the bucket that contains it.
func (s *Snapshot) bucketIndex(start time.Time) (int, bool) {
	size := s.Granularity.Duration()
	start = domain.Bucket(start, size)
	off := start.Sub(s.From)
	if off < 0 {
		return 0, false
	}
	idx := int(off / size)
	if idx < 0 || idx >= len(s.Buckets) {
		return 0, false
	}
	return idx, true
}

func (s *Snapshot) addTraffic(ctx context.Context, r Reader) error {
	size := s.Granularity.Duration()
	byName := make(map[string]*InterfaceStat)
	stat := func(name string) *InterfaceStat {
		if st := byName[name]; st != nil {
			return st
		}
		st := &InterfaceStat{Name: name}
		byName[name] = st
		return st
	}

	for _, spec := range []struct {
		metric string
		rx     bool
	}{{"rx_bytes", true}, {"tx_bytes", false}} {
		rows, err := r.CounterBuckets(ctx, store.CounterBucketQuery{
			Source: "iface", Metric: spec.metric, GroupLabel: "iface",
			Since: s.From, Until: s.To, Bucket: size,
		})
		if err != nil {
			return fmt.Errorf("stats: traffic %s: %w", spec.metric, err)
		}
		for _, row := range rows {
			idx, ok := s.bucketIndex(row.Start)
			if !ok || row.Group == "" {
				continue
			}
			n := counterBytes(row.Delta)
			if spec.rx {
				s.Buckets[idx].RxBytes = addUint(s.Buckets[idx].RxBytes, n)
				stat(row.Group).RxBytes = addUint(stat(row.Group).RxBytes, n)
				s.TotalRxBytes = addUint(s.TotalRxBytes, n)
			} else {
				s.Buckets[idx].TxBytes = addUint(s.Buckets[idx].TxBytes, n)
				stat(row.Group).TxBytes = addUint(stat(row.Group).TxBytes, n)
				s.TotalTxBytes = addUint(s.TotalTxBytes, n)
			}
		}
	}

	for _, spec := range []struct {
		metric string
		rx     bool
	}{{"rx_rate", true}, {"tx_rate", false}} {
		rows, err := r.MetricBuckets(ctx, store.MetricBucketQuery{
			Source: "iface", Metric: spec.metric, Since: s.From, Until: s.To, Bucket: size,
		})
		if err != nil {
			return fmt.Errorf("stats: rate %s: %w", spec.metric, err)
		}
		for _, row := range rows {
			idx, ok := s.bucketIndex(row.Start)
			if !ok {
				continue
			}
			if spec.rx {
				s.Buckets[idx].RxRateAvg = row.Avg
				s.Buckets[idx].RxRateMax = row.Max
			} else {
				s.Buckets[idx].TxRateAvg = row.Avg
				s.Buckets[idx].TxRateMax = row.Max
			}
		}
		groups, err := r.MetricGroups(ctx, store.MetricGroupQuery{
			Source: "iface", Metric: spec.metric, GroupLabel: "iface",
			Since: s.From, Until: s.To,
		})
		if err != nil {
			return fmt.Errorf("stats: interface rate %s: %w", spec.metric, err)
		}
		for _, row := range groups {
			if row.Group == "" {
				continue
			}
			st := stat(row.Group)
			if spec.rx {
				st.RxRateAvg, st.RxRateMax = row.Avg, row.Max
			} else {
				st.TxRateAvg, st.TxRateMax = row.Avg, row.Max
			}
		}
	}

	s.Interfaces = make([]InterfaceStat, 0, len(byName))
	for _, st := range byName {
		s.Interfaces = append(s.Interfaces, *st)
	}
	sort.Slice(s.Interfaces, func(i, j int) bool {
		ai := float64(s.Interfaces[i].RxBytes) + float64(s.Interfaces[i].TxBytes)
		aj := float64(s.Interfaces[j].RxBytes) + float64(s.Interfaces[j].TxBytes)
		if ai != aj {
			return ai > aj
		}
		return s.Interfaces[i].Name < s.Interfaces[j].Name
	})
	return nil
}

func (s *Snapshot) addProbes(ctx context.Context, r Reader) error {
	if err := s.addProbeOK(ctx, r, "ping", func(b *Bucket, samples, ok int64) {
		b.PingSamples, b.PingOK = samples, ok
	}); err != nil {
		return err
	}
	if err := s.addProbeBucket(ctx, r, "ping", "rtt_ms", func(b *Bucket, avg, max float64) {
		b.PingAvgMS, b.PingMaxMS = avg, max
	}); err != nil {
		return err
	}
	if err := s.addProbeBucket(ctx, r, "ping", "loss_percent", func(b *Bucket, _, max float64) {
		b.PingMaxLoss = max
	}); err != nil {
		return err
	}
	if err := s.addProbeOK(ctx, r, "dns", func(b *Bucket, samples, ok int64) {
		b.DNSSamples, b.DNSOK = samples, ok
	}); err != nil {
		return err
	}
	if err := s.addProbeBucket(ctx, r, "dns", "duration_ms", func(b *Bucket, avg, max float64) {
		b.DNSAvgMS, b.DNSMaxMS = avg, max
	}); err != nil {
		return err
	}
	if err := s.addProbeOK(ctx, r, "http", func(b *Bucket, samples, ok int64) {
		b.HTTPSamples, b.HTTPOK = samples, ok
	}); err != nil {
		return err
	}
	return s.addProbeBucket(ctx, r, "http", "duration_ms", func(b *Bucket, avg, max float64) {
		b.HTTPAvgMS, b.HTTPMaxMS = avg, max
	})
}

func (s *Snapshot) addProbeOK(ctx context.Context, r Reader, source string,
	set func(*Bucket, int64, int64)) error {
	rows, err := r.MetricBuckets(ctx, store.MetricBucketQuery{
		Source: source, Metric: "ok", Since: s.From, Until: s.To, Bucket: s.Granularity.Duration(),
	})
	if err != nil {
		return fmt.Errorf("stats: %s ok: %w", source, err)
	}
	for _, row := range rows {
		if idx, ok := s.bucketIndex(row.Start); ok {
			set(&s.Buckets[idx], row.Count, okCount(row.Sum))
		}
	}
	return nil
}

func (s *Snapshot) addProbeBucket(ctx context.Context, r Reader, source, metric string,
	set func(*Bucket, float64, float64)) error {
	rows, err := r.MetricBuckets(ctx, store.MetricBucketQuery{
		Source: source, Metric: metric, Since: s.From, Until: s.To, Bucket: s.Granularity.Duration(),
	})
	if err != nil {
		return fmt.Errorf("stats: %s %s: %w", source, metric, err)
	}
	for _, row := range rows {
		if idx, ok := s.bucketIndex(row.Start); ok {
			set(&s.Buckets[idx], row.Avg, row.Max)
		}
	}
	return nil
}

func (s *Snapshot) addProtocols(ctx context.Context, r Reader) error {
	for _, spec := range probeSpecs {
		okRows, err := r.MetricGroups(ctx, store.MetricGroupQuery{
			Source: spec.source, Metric: spec.okMetric, Since: s.From, Until: s.To,
		})
		if err != nil {
			return fmt.Errorf("stats: %s protocol: %w", spec.source, err)
		}
		var samples, okN int64
		for _, row := range okRows {
			samples += row.Count
			okN += okCount(row.Sum)
		}
		if samples == 0 {
			continue
		}
		var avgMS, maxMS float64
		if spec.durationMetric != "" {
			durRows, err := r.MetricGroups(ctx, store.MetricGroupQuery{
				Source: spec.source, Metric: spec.durationMetric, Since: s.From, Until: s.To,
			})
			if err != nil {
				return fmt.Errorf("stats: %s duration: %w", spec.source, err)
			}
			for _, row := range durRows {
				avgMS, maxMS = row.Avg, row.Max
			}
		}
		s.Protocols = append(s.Protocols, ProtocolStat{
			Protocol: spec.source, Samples: samples, OK: okN,
			SuccessPercent: percent(okN, samples), AvgMS: avgMS, MaxMS: maxMS,
		})
	}
	return nil
}

func (s *Snapshot) addDestinations(ctx context.Context, r Reader) error {
	ping, err := s.destinationsFor(ctx, r, "ping", "target", "rtt_ms", true)
	if err != nil {
		return err
	}
	dns, err := s.destinationsFor(ctx, r, "dns", "host", "duration_ms", false)
	if err != nil {
		return err
	}
	http, err := s.destinationsFor(ctx, r, "http", "url", "duration_ms", false)
	if err != nil {
		return err
	}
	s.Destinations = append(s.Destinations, ping...)
	s.Destinations = append(s.Destinations, dns...)
	s.Destinations = append(s.Destinations, http...)
	return nil
}

func (s *Snapshot) destinationsFor(ctx context.Context, r Reader, protocol, group, durMetric string,
	withLoss bool) ([]Destination, error) {
	okRows, err := r.MetricGroups(ctx, store.MetricGroupQuery{
		Source: protocol, Metric: "ok", GroupLabel: group, Since: s.From, Until: s.To,
	})
	if err != nil {
		return nil, fmt.Errorf("stats: %s destinations: %w", protocol, err)
	}
	durRows, err := r.MetricGroups(ctx, store.MetricGroupQuery{
		Source: protocol, Metric: durMetric, GroupLabel: group, Since: s.From, Until: s.To,
	})
	if err != nil {
		return nil, fmt.Errorf("stats: %s destination %s: %w", protocol, durMetric, err)
	}
	var lossRows []store.MetricGroup
	if withLoss {
		lossRows, err = r.MetricGroups(ctx, store.MetricGroupQuery{
			Source: protocol, Metric: "loss_percent", GroupLabel: group, Since: s.From, Until: s.To,
		})
		if err != nil {
			return nil, fmt.Errorf("stats: %s destination loss: %w", protocol, err)
		}
	}

	byTarget := make(map[string]*Destination)
	get := func(target string) *Destination {
		if d := byTarget[target]; d != nil {
			return d
		}
		d := &Destination{Protocol: protocol, Target: target}
		byTarget[target] = d
		return d
	}
	for _, row := range okRows {
		if row.Group == "" {
			continue
		}
		d := get(row.Group)
		d.Samples += row.Count
		d.OK += okCount(row.Sum)
	}
	for _, row := range durRows {
		if row.Group == "" {
			continue
		}
		d := get(row.Group)
		d.AvgMS, d.MaxMS = row.Avg, row.Max
	}
	for _, row := range lossRows {
		if row.Group == "" {
			continue
		}
		d := get(row.Group)
		d.LossAvgPercent, d.LossMaxPercent = row.Avg, row.Max
	}

	out := make([]Destination, 0, len(byTarget))
	for _, d := range byTarget {
		d.SuccessPercent = percent(d.OK, d.Samples)
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out, nil
}

func (s *Snapshot) addEvents(ctx context.Context, r Reader) error {
	events, err := r.Events(ctx, store.EventFilter{Since: s.From, Until: s.To})
	if err != nil {
		return fmt.Errorf("stats: events: %w", err)
	}
	type key struct{ typ, sev string }
	counts := make(map[key]int)
	for _, ev := range events {
		s.TotalEvents++
		if idx, ok := s.bucketIndex(ev.StartedAt); ok {
			s.Buckets[idx].Events++
		}
		counts[key{ev.Type, string(ev.Severity)}]++
	}
	s.Events = make([]EventStat, 0, len(counts))
	for k, n := range counts {
		s.Events = append(s.Events, EventStat{Type: k.typ, Severity: k.sev, Count: n})
	}
	sort.Slice(s.Events, func(i, j int) bool {
		if s.Events[i].Count != s.Events[j].Count {
			return s.Events[i].Count > s.Events[j].Count
		}
		if s.Events[i].Type != s.Events[j].Type {
			return s.Events[i].Type < s.Events[j].Type
		}
		return s.Events[i].Severity < s.Events[j].Severity
	})
	return nil
}

func (s *Snapshot) addPeaks(ctx context.Context, r Reader) error {
	specs := []struct {
		source, metric, label string
		dst                   **Peak
	}{
		{"iface", "rx_rate", "iface", &s.Peaks.RxRate},
		{"iface", "tx_rate", "iface", &s.Peaks.TxRate},
		{"ping", "rtt_ms", "target", &s.Peaks.PingRTT},
		{"ping", "loss_percent", "target", &s.Peaks.PingLoss},
		{"dns", "duration_ms", "host", &s.Peaks.DNSDuration},
		{"http", "duration_ms", "url", &s.Peaks.HTTPDuration},
	}
	for _, spec := range specs {
		m, ok, err := r.ExtremeMetric(ctx, store.MetricExtremeQuery{
			Source: spec.source, Metric: spec.metric, Since: s.From, Until: s.To,
		})
		if err != nil {
			return fmt.Errorf("stats: peak %s/%s: %w", spec.source, spec.metric, err)
		}
		if !ok {
			continue
		}
		*spec.dst = &Peak{
			Value:   m.Value,
			At:      m.Timestamp.UTC(),
			Subject: m.Labels.Get(spec.label),
		}
	}

	var bestBytes uint64
	var bestEvents int
	for i := range s.Buckets {
		b := &s.Buckets[i]
		if total := addUint(b.RxBytes, b.TxBytes); total > 0 && total > bestBytes {
			bestBytes = total
			s.Peaks.BusiestBucket = &BucketPeak{Start: b.Start, Value: total}
		}
		if b.Events > bestEvents {
			bestEvents = b.Events
			s.Peaks.MostEvents = &BucketPeak{Start: b.Start, Value: uint64(b.Events)}
		}
	}
	return nil
}

func addUint(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}

func counterBytes(v float64) uint64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	r := math.Round(v)
	if r >= float64(math.MaxUint64) {
		return math.MaxUint64
	}
	return uint64(r)
}

func okCount(sum float64) int64 {
	if math.IsNaN(sum) || math.IsInf(sum, 0) || sum <= 0 {
		return 0
	}
	r := math.Round(sum)
	if r >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(r)
}

func percent(ok, samples int64) float64 {
	if samples <= 0 {
		return 0
	}
	return 100 * float64(ok) / float64(samples)
}
