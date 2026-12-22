// modules/store/aggregate_test.go
// Tests for aggregate queries: metric buckets, label groups, extremes and counter deltas.
// Used by go test only; depends on modules/store, modules/domain and the standard library.

package store

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func seedAggregate(t *testing.T, s *Store) {
	t.Helper()
	w := mustWriter(t, s)
	ctx := context.Background()
	at := func(sec int, source, metric, iface string, value float64) domain.Metric {
		return domain.Metric{
			Timestamp: testBase.Add(time.Duration(sec) * time.Second),
			Source:    source,
			Metric:    metric,
			Labels:    domain.Labels{"iface": iface},
			Value:     value,
		}
	}
	batch := []domain.Metric{
		at(0, "iface", "rx_rate", "eth0", 10),
		at(10, "iface", "rx_rate", "eth0", 20),
		at(70, "iface", "rx_rate", "eth0", 30),
		at(5, "iface", "rx_rate", "wlan0", 5),
		at(0, "iface", "rx_bytes", "eth0", 100),
		at(10, "iface", "rx_bytes", "eth0", 150),
		at(20, "iface", "rx_bytes", "eth0", 50),
		at(30, "iface", "rx_bytes", "eth0", 80),
		at(70, "iface", "rx_bytes", "eth0", 100),
		at(0, "iface", "rx_bytes", "wlan0", 10),
		at(10, "iface", "rx_bytes", "wlan0", 25),
		at(0, "ping", "rtt_ms", "", 0),
	}
	if _, err := w.WriteMetrics(ctx, batch); err != nil {
		t.Fatalf("WriteMetrics: %v", err)
	}
}

func TestMetricBuckets(t *testing.T) {
	s := newTestStore(t)
	seedAggregate(t, s)
	ctx := context.Background()

	got, err := s.Reader().MetricBuckets(ctx, MetricBucketQuery{
		Source: "iface", Metric: "rx_rate", GroupLabel: "iface",
		Since: testBase, Until: testBase.Add(2 * time.Minute), Bucket: time.Minute,
	})
	if err != nil {
		t.Fatalf("MetricBuckets: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d buckets, want 3: %+v", len(got), got)
	}
	first := got[0]
	if !first.Start.Equal(testBase) || first.Group != "eth0" || first.Count != 2 {
		t.Errorf("first bucket = %+v", first)
	}
	if first.Sum != 30 || first.Avg != 15 || first.Min != 10 || first.Max != 20 {
		t.Errorf("first bucket aggregates = %+v", first)
	}
	if got[1].Group != "wlan0" || got[1].Start != first.Start || got[1].Avg != 5 {
		t.Errorf("second bucket = %+v", got[1])
	}
	if !got[2].Start.Equal(testBase.Add(time.Minute)) || got[2].Group != "eth0" || got[2].Max != 30 {
		t.Errorf("third bucket = %+v", got[2])
	}

	all, err := s.Reader().MetricBuckets(ctx, MetricBucketQuery{
		Source: "iface", Metric: "rx_rate", Bucket: time.Minute,
	})
	if err != nil {
		t.Fatalf("MetricBuckets without group: %v", err)
	}
	if len(all) != 2 || all[0].Group != "" || all[0].Count != 3 || all[0].Avg != 35.0/3 {
		t.Errorf("ungrouped buckets = %+v", all)
	}
	if math.Abs(all[0].Avg-35.0/3) > 1e-9 {
		t.Errorf("ungrouped average = %v, want %v", all[0].Avg, 35.0/3)
	}

	none, err := s.Reader().MetricBuckets(ctx, MetricBucketQuery{
		Source: "iface", Metric: "missing", Bucket: time.Minute,
	})
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("empty MetricBuckets = %v, %v; want non-nil empty", none, err)
	}
}

func TestMetricGroups(t *testing.T) {
	s := newTestStore(t)
	seedAggregate(t, s)
	ctx := context.Background()

	got, err := s.Reader().MetricGroups(ctx, MetricGroupQuery{
		Source: "iface", Metric: "rx_rate", GroupLabel: "iface",
	})
	if err != nil {
		t.Fatalf("MetricGroups: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d groups, want 2: %+v", len(got), got)
	}
	if got[0].Group != "eth0" || got[0].Count != 3 || got[0].Sum != 60 || got[0].Avg != 20 {
		t.Errorf("eth0 group = %+v", got[0])
	}
	if got[0].Min != 10 || got[0].Max != 30 {
		t.Errorf("eth0 min/max = %v/%v", got[0].Min, got[0].Max)
	}
	if got[1].Group != "wlan0" || got[1].Count != 1 || got[1].Avg != 5 {
		t.Errorf("wlan0 group = %+v", got[1])
	}

	all, err := s.Reader().MetricGroups(ctx, MetricGroupQuery{
		Source: "iface", Metric: "rx_rate", Since: testBase, Until: testBase.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("MetricGroups without label: %v", err)
	}
	if len(all) != 1 || all[0].Group != "" || all[0].Count != 3 || all[0].Max != 20 {
		t.Errorf("ungrouped = %+v", all)
	}
	none, err := s.Reader().MetricGroups(ctx, MetricGroupQuery{Source: "iface", Metric: "missing"})
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("empty MetricGroups = %v, %v; want non-nil empty", none, err)
	}
}

func TestExtremeMetric(t *testing.T) {
	s := newTestStore(t)
	seedAggregate(t, s)
	ctx := context.Background()

	high, ok, err := s.Reader().ExtremeMetric(ctx, MetricExtremeQuery{
		Source: "iface", Metric: "rx_rate",
	})
	if err != nil || !ok {
		t.Fatalf("ExtremeMetric high = %v, %v", ok, err)
	}
	if high.Value != 30 || high.Labels.Get("iface") != "eth0" ||
		!high.Timestamp.Equal(testBase.Add(70*time.Second)) {
		t.Errorf("high = %+v", high)
	}
	low, ok, err := s.Reader().ExtremeMetric(ctx, MetricExtremeQuery{
		Source: "iface", Metric: "rx_rate", Lowest: true,
	})
	if err != nil || !ok || low.Value != 5 || low.Labels.Get("iface") != "wlan0" {
		t.Errorf("low = %+v, %v, %v", low, ok, err)
	}
	_, ok, err = s.Reader().ExtremeMetric(ctx, MetricExtremeQuery{
		Source: "iface", Metric: "missing",
	})
	if err != nil || ok {
		t.Errorf("missing ExtremeMetric = %v, %v; want false, nil", ok, err)
	}
}

func TestCounterBuckets(t *testing.T) {
	s := newTestStore(t)
	seedAggregate(t, s)
	ctx := context.Background()

	got, err := s.Reader().CounterBuckets(ctx, CounterBucketQuery{
		Source: "iface", Metric: "rx_bytes", GroupLabel: "iface",
		Since: testBase, Until: testBase.Add(2 * time.Minute), Bucket: time.Minute,
	})
	if err != nil {
		t.Fatalf("CounterBuckets: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d counter buckets, want 3: %+v", len(got), got)
	}
	if !got[0].Start.Equal(testBase) || got[0].Group != "eth0" || got[0].Delta != 80 {
		t.Errorf("first = %+v, want eth0 80", got[0])
	}
	if got[1].Group != "wlan0" || got[1].Delta != 15 {
		t.Errorf("second = %+v, want wlan0 15", got[1])
	}
	if !got[2].Start.Equal(testBase.Add(time.Minute)) || got[2].Group != "eth0" || got[2].Delta != 20 {
		t.Errorf("third = %+v, want eth0 20", got[2])
	}

	window, err := s.Reader().CounterBuckets(ctx, CounterBucketQuery{
		Source: "iface", Metric: "rx_bytes", GroupLabel: "iface",
		Since: testBase.Add(15 * time.Second), Until: testBase.Add(2 * time.Minute), Bucket: time.Minute,
	})
	if err != nil {
		t.Fatalf("CounterBuckets window: %v", err)
	}
	if len(window) != 2 || window[0].Group != "eth0" || window[0].Delta != 30 ||
		window[1].Delta != 20 {
		t.Errorf("window = %+v, want eth0 30 then eth0 20", window)
	}
	none, err := s.Reader().CounterBuckets(ctx, CounterBucketQuery{
		Source: "iface", Metric: "missing", Bucket: time.Minute,
	})
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("empty CounterBuckets = %v, %v; want non-nil empty", none, err)
	}
}

func TestAggregateValidation(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	r := s.Reader()

	if _, err := r.MetricBuckets(ctx, MetricBucketQuery{Metric: "m", Bucket: time.Minute}); err == nil {
		t.Error("MetricBuckets without source succeeded")
	}
	if _, err := r.MetricBuckets(ctx, MetricBucketQuery{Source: "s", Bucket: time.Minute}); err == nil {
		t.Error("MetricBuckets without metric succeeded")
	}
	if _, err := r.MetricBuckets(ctx, MetricBucketQuery{
		Source: "s", Metric: "m", GroupLabel: "iface;drop", Bucket: time.Minute,
	}); err == nil {
		t.Error("MetricBuckets with invalid label succeeded")
	}
	if _, err := r.MetricBuckets(ctx, MetricBucketQuery{Source: "s", Metric: "m"}); err == nil {
		t.Error("MetricBuckets with zero bucket succeeded")
	}
	if _, err := r.CounterBuckets(ctx, CounterBucketQuery{
		Source: "s", Metric: "m", Bucket: time.Microsecond,
	}); err == nil {
		t.Error("CounterBuckets with sub-millisecond bucket succeeded")
	}
	if _, err := r.MetricGroups(ctx, MetricGroupQuery{
		Source: "s", Metric: "m", Since: testBase, Until: testBase.Add(-time.Hour),
	}); err == nil {
		t.Error("MetricGroups with until before since succeeded")
	}
	if _, err := r.MetricGroups(ctx, MetricGroupQuery{Source: "s"}); err == nil {
		t.Error("MetricGroups without metric succeeded")
	}
	if _, _, err := r.ExtremeMetric(ctx, MetricExtremeQuery{Source: "s"}); err == nil {
		t.Error("ExtremeMetric without metric succeeded")
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.MetricBuckets(canceled, MetricBucketQuery{
		Source: "s", Metric: "m", Bucket: time.Minute,
	}); err == nil {
		t.Error("MetricBuckets with canceled context succeeded")
	}
}
