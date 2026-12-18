// modules/store/reader_test.go
// Tests for Reader: metric and event filters, ordering, counts and context cancellation.
// Used by go test only; depends on modules/store, modules/domain and the standard library.

package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }

// seedMetrics stores 10 "iface/rx_rate" samples (value i at testBase+i min)
// and 5 "ping/rtt_ms" samples (value 10+i at testBase+2i min).
func seedMetrics(t *testing.T, s *Store) {
	t.Helper()
	w := mustWriter(t, s)
	var batch []domain.Metric
	for i := 0; i < 10; i++ {
		batch = append(batch, metricAt(testBase.Add(minutes(i)), "iface", "rx_rate", float64(i)))
	}
	for i := 0; i < 5; i++ {
		batch = append(batch, metricAt(testBase.Add(minutes(2*i)), "ping", "rtt_ms", float64(10+i)))
	}
	if _, err := w.WriteMetrics(context.Background(), batch); err != nil {
		t.Fatalf("seed metrics: %v", err)
	}
}

func values(ms []domain.Metric) []float64 {
	out := make([]float64, len(ms))
	for i, m := range ms {
		out[i] = m.Value
	}
	return out
}

func equalFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestLatestMetricsFilters(t *testing.T) {
	s := newTestStore(t)
	seedMetrics(t, s)
	r := s.Reader()
	ctx := context.Background()

	tests := []struct {
		name string
		f    MetricFilter
		want []float64 // values in the expected order
	}{
		{"unknown source matches nothing", MetricFilter{Source: "none"}, []float64{}},
		{"by source", MetricFilter{Source: "ping"}, []float64{10, 11, 12, 13, 14}},
		{"by metric", MetricFilter{Metric: "rtt_ms"}, []float64{10, 11, 12, 13, 14}},
		{"source and metric that do not go together", MetricFilter{Source: "ping", Metric: "rx_rate"}, []float64{}},
		{"since is inclusive", MetricFilter{Source: "iface", Since: testBase.Add(minutes(7))}, []float64{7, 8, 9}},
		{"until is exclusive", MetricFilter{Source: "iface", Until: testBase.Add(minutes(3))}, []float64{0, 1, 2}},
		{
			"window since and until",
			MetricFilter{Source: "iface", Since: testBase.Add(minutes(2)), Until: testBase.Add(minutes(5))},
			[]float64{2, 3, 4},
		},
		{"limit ascending keeps the oldest", MetricFilter{Source: "iface", Limit: 3}, []float64{0, 1, 2}},
		{"descending", MetricFilter{Source: "ping", Desc: true}, []float64{14, 13, 12, 11, 10}},
		{"limit descending keeps the most recent", MetricFilter{Source: "iface", Desc: true, Limit: 3}, []float64{9, 8, 7}},
		{
			"everything combined",
			MetricFilter{
				Source: "iface", Metric: "rx_rate", Since: testBase.Add(minutes(1)),
				Until: testBase.Add(minutes(8)), Desc: true, Limit: 2,
			},
			[]float64{7, 6},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.LatestMetrics(ctx, tt.f)
			if err != nil {
				t.Fatalf("LatestMetrics: %v", err)
			}
			if got == nil {
				t.Error("LatestMetrics returned a nil slice")
			}
			if !equalFloats(values(got), tt.want) {
				t.Errorf("values = %v, want %v", values(got), tt.want)
			}
		})
	}
}

func TestLatestMetricsNoFilterOrdersByTimeThenInsertion(t *testing.T) {
	s := newTestStore(t)
	seedMetrics(t, s)
	got, err := s.Reader().LatestMetrics(context.Background(), MetricFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 15 {
		t.Fatalf("got %d metrics, want 15", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i].Timestamp.Before(got[i-1].Timestamp) {
			t.Fatalf("metrics are not ordered by ascending timestamp at index %d", i)
		}
	}
	first := got[0]
	if first.Timestamp.Location() != time.UTC || !first.Timestamp.Equal(testBase) {
		t.Errorf("first timestamp = %v, want %v in UTC", first.Timestamp, testBase)
	}
	if first.Labels == nil {
		t.Error("Labels is nil, want an empty map")
	}
}

// seedEvents stores four events and returns their ids in start order.
//
//	e1 link_down  error     start +0   closed +10
//	e2 link_down  warning   start +20  open
//	e3 dns_fail   critical  start +30  open
//	e4 dns_fail   info      start +40  closed +41
func seedEvents(t *testing.T, s *Store) []int64 {
	t.Helper()
	s.now = func() time.Time { return testBase.Add(48 * time.Hour) }
	w := mustWriter(t, s)
	ctx := context.Background()

	specs := []struct {
		typ   string
		sev   domain.Severity
		start int
		end   int // minutes; -1 = stays open
	}{
		{"link_down", domain.SeverityError, 0, 10},
		{"link_down", domain.SeverityWarning, 20, -1},
		{"dns_fail", domain.SeverityCritical, 30, -1},
		{"dns_fail", domain.SeverityInfo, 40, 41},
	}
	var ids []int64
	for _, sp := range specs {
		id, err := w.WriteEvent(ctx, domain.Event{Type: sp.typ, Severity: sp.sev, StartedAt: testBase.Add(minutes(sp.start))})
		if err != nil {
			t.Fatalf("seed event: %v", err)
		}
		if sp.end >= 0 {
			if err := w.CloseEvent(ctx, id, testBase.Add(minutes(sp.end))); err != nil {
				t.Fatalf("close seed event: %v", err)
			}
		}
		ids = append(ids, id)
	}
	return ids
}

func eventIDs(es []domain.Event) []int64 {
	out := make([]int64, len(es))
	for i, e := range es {
		out[i] = e.ID
	}
	return out
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestEventsFilters(t *testing.T) {
	s := newTestStore(t)
	ids := seedEvents(t, s)
	e1, e2, e3, e4 := ids[0], ids[1], ids[2], ids[3]
	r := s.Reader()
	ctx := context.Background()

	tests := []struct {
		name string
		f    EventFilter
		want []int64
	}{
		{"no filter", EventFilter{}, []int64{e1, e2, e3, e4}},
		{"by type", EventFilter{Type: "link_down"}, []int64{e1, e2}},
		{"by other type", EventFilter{Type: "dns_fail"}, []int64{e3, e4}},
		{"by severity", EventFilter{Severity: domain.SeverityCritical}, []int64{e3}},
		{"type and severity", EventFilter{Type: "dns_fail", Severity: domain.SeverityInfo}, []int64{e4}},
		{"since is inclusive", EventFilter{Since: testBase.Add(minutes(30))}, []int64{e3, e4}},
		{"until is exclusive", EventFilter{Until: testBase.Add(minutes(30))}, []int64{e1, e2}},
		{"window", EventFilter{Since: testBase.Add(minutes(10)), Until: testBase.Add(minutes(35))}, []int64{e2, e3}},
		{"open only", EventFilter{OpenOnly: true}, []int64{e2, e3}},
		{"open only and type", EventFilter{OpenOnly: true, Type: "link_down"}, []int64{e2}},
		{"limit keeps the oldest", EventFilter{Limit: 2}, []int64{e1, e2}},
		{"unknown severity matches nothing", EventFilter{Severity: "fatal"}, []int64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Events(ctx, tt.f)
			if err != nil {
				t.Fatalf("Events: %v", err)
			}
			if got == nil {
				t.Error("Events returned a nil slice")
			}
			if !equalIDs(eventIDs(got), tt.want) {
				t.Errorf("ids = %v, want %v", eventIDs(got), tt.want)
			}
		})
	}
}

func TestEventsDecodeFields(t *testing.T) {
	s := newTestStore(t)
	seedEvents(t, s)
	got, err := s.Reader().Events(context.Background(), EventFilter{})
	if err != nil || len(got) != 4 {
		t.Fatalf("Events = %d, %v; want 4, nil", len(got), err)
	}
	first, second := got[0], got[1]
	if first.IsOpen() || first.EndedAt.Location() != time.UTC || !first.EndedAt.Equal(testBase.Add(minutes(10))) {
		t.Errorf("closed event EndedAt = %v, want %v in UTC", first.EndedAt, testBase.Add(minutes(10)))
	}
	if !second.IsOpen() || second.EndedAt != nil {
		t.Errorf("open event EndedAt = %v, want nil", second.EndedAt)
	}
	for _, e := range got {
		if e.Labels == nil || e.Payload == nil {
			t.Errorf("event %d: Labels or Payload is nil, want empty maps", e.ID)
		}
		if e.StartedAt.Location() != time.UTC {
			t.Errorf("event %d: StartedAt is not in UTC", e.ID)
		}
	}
}

func TestCountsMatchUnlimitedResults(t *testing.T) {
	s := newTestStore(t)
	seedMetrics(t, s)
	seedEvents(t, s)
	r := s.Reader()
	ctx := context.Background()

	for _, f := range []MetricFilter{
		{},
		{Source: "iface"},
		{Metric: "rtt_ms"},
		{Source: "ping", Metric: "rx_rate"},
		{Since: testBase.Add(minutes(4)), Until: testBase.Add(minutes(9))},
	} {
		list, err := r.LatestMetrics(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		n, err := r.CountMetrics(ctx, f)
		if err != nil || n != int64(len(list)) {
			t.Errorf("CountMetrics(%+v) = %d, %v; want %d", f, n, err, len(list))
		}
		// Limit and Desc do not change the count.
		limited := f
		limited.Limit, limited.Desc = 1, true
		if n2, err := r.CountMetrics(ctx, limited); err != nil || n2 != n {
			t.Errorf("CountMetrics with Limit = %d, %v; want %d", n2, err, n)
		}
	}

	for _, f := range []EventFilter{
		{},
		{Type: "link_down"},
		{Severity: domain.SeverityCritical},
		{OpenOnly: true},
		{Since: testBase.Add(minutes(10)), Until: testBase.Add(minutes(35))},
	} {
		list, err := r.Events(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		n, err := r.CountEvents(ctx, f)
		if err != nil || n != int64(len(list)) {
			t.Errorf("CountEvents(%+v) = %d, %v; want %d", f, n, err, len(list))
		}
		limited := f
		limited.Limit = 1
		if n2, err := r.CountEvents(ctx, limited); err != nil || n2 != n {
			t.Errorf("CountEvents with Limit = %d, %v; want %d", n2, err, n)
		}
	}
}

func TestReaderCancelledContext(t *testing.T) {
	s := newTestStore(t)
	seedMetrics(t, s)
	seedEvents(t, s)
	r := s.Reader()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := r.LatestMetrics(ctx, MetricFilter{}); !errors.Is(err, context.Canceled) {
		t.Errorf("LatestMetrics error = %v, want context.Canceled", err)
	}
	if _, err := r.Events(ctx, EventFilter{}); !errors.Is(err, context.Canceled) {
		t.Errorf("Events error = %v, want context.Canceled", err)
	}
	if _, err := r.CountMetrics(ctx, MetricFilter{}); !errors.Is(err, context.Canceled) {
		t.Errorf("CountMetrics error = %v, want context.Canceled", err)
	}
	if _, err := r.CountEvents(ctx, EventFilter{}); !errors.Is(err, context.Canceled) {
		t.Errorf("CountEvents error = %v, want context.Canceled", err)
	}
}

func TestReaderEmptyStore(t *testing.T) {
	s := newTestStore(t)
	r := s.Reader()
	ctx := context.Background()

	ms, err := r.LatestMetrics(ctx, MetricFilter{})
	if err != nil || ms == nil || len(ms) != 0 {
		t.Errorf("LatestMetrics on an empty store = %#v, %v; want an empty non-nil slice", ms, err)
	}
	es, err := r.Events(ctx, EventFilter{})
	if err != nil || es == nil || len(es) != 0 {
		t.Errorf("Events on an empty store = %#v, %v; want an empty non-nil slice", es, err)
	}
}

func TestReaderWorksOnReadOnlyStore(t *testing.T) {
	path := t.TempDir() + "/telemetry.db"
	rw, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	seedMetrics(t, rw)
	if err := rw.Close(); err != nil {
		t.Fatal(err)
	}

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()
	got, err := ro.Reader().LatestMetrics(context.Background(), MetricFilter{Source: "ping", Desc: true, Limit: 2})
	if err != nil || !equalFloats(values(got), []float64{14, 13}) {
		t.Errorf("read-only LatestMetrics = %v, %v; want [14 13]", values(got), err)
	}
}
