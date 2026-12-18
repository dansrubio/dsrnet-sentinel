// modules/store/writer_test.go
// Tests for Writer: validation, batches, events, JSON round-trips, concurrency and a 10k-batch benchmark.
// Used by go test only; depends on modules/store, modules/domain and the standard library.

package store

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// testBase is a fixed instant, at whole milliseconds, used to build timestamps.
var testBase = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func mustWriter(t *testing.T, s *Store) *Writer {
	t.Helper()
	w, err := s.Writer()
	if err != nil {
		t.Fatalf("Writer: %v", err)
	}
	return w
}

// metricAt builds a metric directly, as the store must accept such structs.
func metricAt(ts time.Time, source, name string, value float64) domain.Metric {
	return domain.Metric{Timestamp: ts, Source: source, Metric: name, Value: value}
}

func mustCountMetrics(t *testing.T, s *Store) int64 {
	t.Helper()
	n, err := s.Reader().CountMetrics(context.Background(), MetricFilter{})
	if err != nil {
		t.Fatalf("CountMetrics: %v", err)
	}
	return n
}

func mustCountEvents(t *testing.T, s *Store) int64 {
	t.Helper()
	n, err := s.Reader().CountEvents(context.Background(), EventFilter{})
	if err != nil {
		t.Fatalf("CountEvents: %v", err)
	}
	return n
}

func TestWriteMetricValid(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	ctx := context.Background()

	m, err := domain.NewMetric(testBase, "iface", "rx_rate", domain.Labels{"iface": "eth0"}, 1234.5)
	if err != nil {
		t.Fatalf("NewMetric: %v", err)
	}
	if err := w.WriteMetric(ctx, m); err != nil {
		t.Fatalf("WriteMetric: %v", err)
	}

	got, err := s.Reader().LatestMetrics(ctx, MetricFilter{})
	if err != nil || len(got) != 1 {
		t.Fatalf("LatestMetrics = %v, %v; want 1 metric", got, err)
	}
	g := got[0]
	if !g.Timestamp.Equal(testBase) || g.Timestamp.Location() != time.UTC {
		t.Errorf("Timestamp = %v (%v), want %v in UTC", g.Timestamp, g.Timestamp.Location(), testBase)
	}
	wantLabels := domain.Labels{"iface": "eth0"}
	if g.Source != "iface" || g.Metric != "rx_rate" || g.Value != 1234.5 || !g.Labels.Equal(wantLabels) {
		t.Errorf("stored metric = %+v", g)
	}
}

func TestWriteMetricConvertsToUTC(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	zone := time.FixedZone("UTC-4", -4*3600)
	local := testBase.In(zone)

	if err := w.WriteMetric(context.Background(), metricAt(local, "s", "m", 1)); err != nil {
		t.Fatalf("WriteMetric: %v", err)
	}
	var ts int64
	if err := s.db.QueryRow(`SELECT ts FROM metrics`).Scan(&ts); err != nil {
		t.Fatal(err)
	}
	if ts != testBase.UnixMilli() {
		t.Errorf("stored ts = %d, want %d (unix millis UTC)", ts, testBase.UnixMilli())
	}
}

func TestWriteMetricInvalid(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)

	tests := []struct {
		name    string
		m       domain.Metric
		wantErr error // nil: only a non-nil error is required
	}{
		{"empty source", metricAt(testBase, "", "m", 1), domain.ErrEmptySource},
		{"blank source", metricAt(testBase, "  \t", "m", 1), domain.ErrEmptySource},
		{"empty metric", metricAt(testBase, "s", "", 1), domain.ErrEmptyMetric},
		{"zero timestamp", metricAt(time.Time{}, "s", "m", 1), domain.ErrZeroTimestamp},
		{"NaN value", metricAt(testBase, "s", "m", math.NaN()), nil},
		{"+Inf value", metricAt(testBase, "s", "m", math.Inf(1)), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := w.WriteMetric(context.Background(), tt.m)
			if err == nil {
				t.Fatal("WriteMetric accepted an invalid metric")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want it to wrap %v", err, tt.wantErr)
			}
		})
	}
	if n := mustCountMetrics(t, s); n != 0 {
		t.Errorf("%d rows stored from invalid metrics, want 0", n)
	}
}

func TestWriteMetricsCount(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	ctx := context.Background()

	if n, err := w.WriteMetrics(ctx, nil); n != 0 || err != nil {
		t.Errorf("WriteMetrics(nil) = %d, %v; want 0, nil", n, err)
	}
	batch := make([]domain.Metric, 25)
	for i := range batch {
		batch[i] = metricAt(testBase.Add(time.Duration(i)*time.Second), "iface", "rx_rate", float64(i))
	}
	n, err := w.WriteMetrics(ctx, batch)
	if err != nil || n != len(batch) {
		t.Fatalf("WriteMetrics = %d, %v; want %d, nil", n, err, len(batch))
	}
	if got := mustCountMetrics(t, s); got != int64(len(batch)) {
		t.Errorf("CountMetrics = %d, want %d", got, len(batch))
	}
}

func TestWriteMetricsRejectsWholeBatch(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)

	batch := []domain.Metric{
		metricAt(testBase, "s", "ok1", 1),
		metricAt(testBase, "s", "", 2), // invalid: empty metric name
		metricAt(testBase, "s", "ok2", 3),
	}
	n, err := w.WriteMetrics(context.Background(), batch)
	if !errors.Is(err, domain.ErrEmptyMetric) {
		t.Fatalf("error = %v, want it to wrap domain.ErrEmptyMetric", err)
	}
	if n != 0 {
		t.Errorf("inserted = %d, want 0", n)
	}
	if got := mustCountMetrics(t, s); got != 0 {
		t.Errorf("CountMetrics = %d, want 0: the batch must be rejected as a whole", got)
	}
}

func TestWriteMetricsRollsBackOnCancel(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	n, err := w.WriteMetrics(ctx, []domain.Metric{metricAt(testBase, "s", "m", 1)})
	if err == nil || n != 0 {
		t.Errorf("WriteMetrics with a cancelled context = %d, %v; want 0 and an error", n, err)
	}
	if got := mustCountMetrics(t, s); got != 0 {
		t.Errorf("CountMetrics = %d, want 0", got)
	}
}

func TestWriteEvent(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	ctx := context.Background()

	started := time.Now().UTC().Truncate(time.Millisecond).Add(-time.Minute)
	e, err := domain.NewEvent("link_down", domain.SeverityError, started, domain.Labels{"iface": "eth0"}, nil)
	if err != nil {
		t.Fatalf("NewEvent: %v", err)
	}
	id, err := w.WriteEvent(ctx, e)
	if err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}
	if id <= 0 {
		t.Fatalf("id = %d, want > 0", id)
	}

	var isNull bool
	if err := s.db.QueryRow(`SELECT ended_at IS NULL FROM events WHERE id = ?`, id).Scan(&isNull); err != nil {
		t.Fatal(err)
	}
	if !isNull {
		t.Error("ended_at is not NULL right after WriteEvent")
	}

	got, err := s.Reader().Events(ctx, EventFilter{})
	if err != nil || len(got) != 1 {
		t.Fatalf("Events = %v, %v; want 1 event", got, err)
	}
	if got[0].ID != id || !got[0].IsOpen() || got[0].Severity != domain.SeverityError || !got[0].StartedAt.Equal(started) {
		t.Errorf("stored event = %+v", got[0])
	}

	// A second event gets a different, larger id; the ID field of the input is ignored.
	e2 := e
	e2.ID = 9999
	id2, err := w.WriteEvent(ctx, e2)
	if err != nil || id2 <= id {
		t.Errorf("second WriteEvent id = %d, %v; want > %d", id2, err, id)
	}
}

func TestWriteEventInvalid(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	closedAt := testBase.Add(time.Minute)

	valid := domain.Event{Type: "t", Severity: domain.SeverityInfo, StartedAt: testBase}
	tests := []struct {
		name    string
		mutate  func(*domain.Event)
		wantErr error // nil: only a non-nil error is required
	}{
		{"empty type", func(e *domain.Event) { e.Type = " " }, domain.ErrEmptyEventType},
		{"invalid severity", func(e *domain.Event) { e.Severity = "fatal" }, domain.ErrInvalidSeverity},
		{"zero start", func(e *domain.Event) { e.StartedAt = time.Time{} }, domain.ErrZeroTimestamp},
		{"already closed", func(e *domain.Event) { e.EndedAt = &closedAt }, nil},
		{"end before start", func(e *domain.Event) { before := testBase.Add(-time.Hour); e.EndedAt = &before }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := valid
			tt.mutate(&e)
			id, err := w.WriteEvent(context.Background(), e)
			if err == nil {
				t.Fatal("WriteEvent accepted an invalid event")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want it to wrap %v", err, tt.wantErr)
			}
			if id != 0 {
				t.Errorf("id = %d, want 0 on error", id)
			}
		})
	}
	if n := mustCountEvents(t, s); n != 0 {
		t.Errorf("%d events stored from invalid input, want 0", n)
	}
}

func TestCloseEvent(t *testing.T) {
	s := newTestStore(t)
	s.now = func() time.Time { return testBase.Add(24 * time.Hour) }
	w := mustWriter(t, s)
	ctx := context.Background()

	id, err := w.WriteEvent(ctx, domain.Event{Type: "t", Severity: domain.SeverityWarning, StartedAt: testBase})
	if err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}

	end := testBase.Add(10 * time.Minute)
	if err := w.CloseEvent(ctx, id, end); err != nil {
		t.Fatalf("CloseEvent: %v", err)
	}
	got, err := s.Reader().Events(ctx, EventFilter{})
	if err != nil || len(got) != 1 {
		t.Fatalf("Events = %v, %v", got, err)
	}
	if got[0].IsOpen() || !got[0].EndedAt.Equal(end) || got[0].EndedAt.Location() != time.UTC {
		t.Errorf("EndedAt = %v, want %v in UTC", got[0].EndedAt, end)
	}

	// Closing again must not overwrite the end time.
	err = w.CloseEvent(ctx, id, end.Add(time.Hour))
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("closing a closed event: error = %v, want ErrNotFound", err)
	}
	got, _ = s.Reader().Events(ctx, EventFilter{})
	if !got[0].EndedAt.Equal(end) {
		t.Errorf("EndedAt changed to %v by the second CloseEvent", got[0].EndedAt)
	}

	if err := w.CloseEvent(ctx, id+1000, end); !errors.Is(err, ErrNotFound) {
		t.Errorf("closing a missing event: error = %v, want ErrNotFound", err)
	}
}

func TestCloseEventRejectsBadEndTimes(t *testing.T) {
	s := newTestStore(t)
	now := testBase.Add(24 * time.Hour)
	s.now = func() time.Time { return now }
	w := mustWriter(t, s)
	ctx := context.Background()

	id, err := w.WriteEvent(ctx, domain.Event{Type: "t", Severity: domain.SeverityInfo, StartedAt: testBase})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.CloseEvent(ctx, id, time.Time{}); !errors.Is(err, domain.ErrZeroTimestamp) {
		t.Errorf("zero end: error = %v, want domain.ErrZeroTimestamp", err)
	}
	if err := w.CloseEvent(ctx, id, now.Add(2*time.Minute)); !errors.Is(err, domain.ErrFutureTimestamp) {
		t.Errorf("far-future end: error = %v, want domain.ErrFutureTimestamp", err)
	}
	// Up to one minute of clock skew is tolerated.
	if err := w.CloseEvent(ctx, id, now.Add(30*time.Second)); err != nil {
		t.Errorf("end within the allowed skew: %v", err)
	}
}

func TestLabelsRoundTripUTF8(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	ctx := context.Background()
	labels := domain.Labels{"interfaz": "enp0s3", "ñandú": "日本語-🙂", "emoji🙂": "café"}

	m := metricAt(testBase, "s", "m", 1)
	m.Labels = labels
	if err := w.WriteMetric(ctx, m); err != nil {
		t.Fatalf("WriteMetric: %v", err)
	}
	e := domain.Event{Type: "t", Severity: domain.SeverityInfo, StartedAt: testBase, Labels: labels}
	if _, err := w.WriteEvent(ctx, e); err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}

	ms, err := s.Reader().LatestMetrics(ctx, MetricFilter{})
	if err != nil || len(ms) != 1 || !ms[0].Labels.Equal(labels) {
		t.Errorf("metric labels = %v, %v; want %v", ms, err, labels)
	}
	es, err := s.Reader().Events(ctx, EventFilter{})
	if err != nil || len(es) != 1 || !es[0].Labels.Equal(labels) {
		t.Errorf("event labels = %v, %v; want %v", es, err, labels)
	}
}

func TestEmptyLabelsAndPayloadAreJSONObjects(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	ctx := context.Background()

	// nil and empty maps must both be stored as "{}", never "null".
	if err := w.WriteMetric(ctx, metricAt(testBase, "s", "nil_labels", 1)); err != nil {
		t.Fatal(err)
	}
	m := metricAt(testBase, "s", "empty_labels", 2)
	m.Labels = domain.Labels{}
	if err := w.WriteMetric(ctx, m); err != nil {
		t.Fatal(err)
	}
	plain := domain.Event{Type: "t", Severity: domain.SeverityInfo, StartedAt: testBase}
	if _, err := w.WriteEvent(ctx, plain); err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{
		`SELECT labels_json FROM metrics`,
		`SELECT labels_json FROM events`,
		`SELECT payload_json FROM events`,
	} {
		rows, err := s.db.Query(q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		for rows.Next() {
			var js string
			if err := rows.Scan(&js); err != nil {
				t.Fatal(err)
			}
			if js != "{}" {
				t.Errorf("%s returned %q, want %q", q, js, "{}")
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
	}

	ms, err := s.Reader().LatestMetrics(ctx, MetricFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.Labels == nil || len(m.Labels) != 0 {
			t.Errorf("metric %q labels = %#v, want an empty non-nil map", m.Metric, m.Labels)
		}
	}
	es, err := s.Reader().Events(ctx, EventFilter{})
	if err != nil || len(es) != 1 || es[0].Labels == nil || es[0].Payload == nil {
		t.Fatalf("event = %+v, %v; want non-nil Labels and Payload", es, err)
	}
}

// Payload numbers come back as float64: that is how encoding/json decodes
// numbers into interface values, so an int written as 3 is read as float64(3).
func TestPayloadRoundTripNested(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	ctx := context.Background()

	payload := map[string]any{
		"count":   3, // read back as float64(3)
		"ratio":   0.25,
		"name":    "café 🙂",
		"nested":  map[string]any{"ok": true, "list": []any{1, "two", 3.5}, "deep": map[string]any{"x": int64(7)}},
		"nothing": nil,
	}
	want := map[string]any{
		"count": float64(3),
		"ratio": 0.25,
		"name":  "café 🙂",
		"nested": map[string]any{
			"ok":   true,
			"list": []any{float64(1), "two", 3.5},
			"deep": map[string]any{"x": float64(7)},
		},
		"nothing": nil,
	}

	e := domain.Event{Type: "t", Severity: domain.SeverityInfo, StartedAt: testBase, Payload: payload}
	if _, err := w.WriteEvent(ctx, e); err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}
	got, err := s.Reader().Events(ctx, EventFilter{})
	if err != nil || len(got) != 1 {
		t.Fatalf("Events = %v, %v", got, err)
	}
	if !reflect.DeepEqual(got[0].Payload, want) {
		t.Errorf("payload = %#v\nwant      %#v", got[0].Payload, want)
	}
}

func TestWriteEventUnencodablePayload(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	e := domain.Event{
		Type: "t", Severity: domain.SeverityInfo, StartedAt: testBase,
		Payload: map[string]any{"bad": make(chan int)},
	}
	if _, err := w.WriteEvent(context.Background(), e); err == nil {
		t.Error("WriteEvent accepted a payload that cannot be encoded as JSON")
	}
	if n := mustCountEvents(t, s); n != 0 {
		t.Errorf("%d events stored, want 0", n)
	}
}

func TestConcurrentWritersAndReaders(t *testing.T) {
	s := newTestStore(t)
	w := mustWriter(t, s)
	r := s.Reader()
	ctx := context.Background()

	const writers, perWriter, readers, readsEach = 4, 500, 4, 100
	errs := make(chan error, writers+readers)
	var wg sync.WaitGroup

	for g := 0; g < writers; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				m := metricAt(testBase.Add(time.Duration(g*perWriter+i)*time.Millisecond), "test", "m", float64(i))
				m.Labels = domain.Labels{"writer": strconv.Itoa(g)}
				if err := w.WriteMetric(ctx, m); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	for g := 0; g < readers; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < readsEach; i++ {
				if _, err := r.CountMetrics(ctx, MetricFilter{}); err != nil {
					errs <- err
					return
				}
				if _, err := r.LatestMetrics(ctx, MetricFilter{Desc: true, Limit: 10}); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent access failed: %v", err)
	}
	if got := mustCountMetrics(t, s); got != writers*perWriter {
		t.Errorf("CountMetrics = %d, want %d", got, writers*perWriter)
	}
}

// BenchmarkWriteMetrics10k measures one WriteMetrics call with 10,000 samples.
// The phase goal is under one second on a laptop.
func BenchmarkWriteMetrics10k(b *testing.B) {
	s, err := Open(b.TempDir() + "/telemetry.db")
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	w, err := s.Writer()
	if err != nil {
		b.Fatal(err)
	}
	batch := make([]domain.Metric, 10_000)
	for i := range batch {
		batch[i] = domain.Metric{
			Timestamp: testBase.Add(time.Duration(i) * time.Millisecond),
			Source:    "iface",
			Metric:    "rx_rate",
			Labels:    domain.Labels{"iface": "eth0"},
			Value:     float64(i),
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if n, err := w.WriteMetrics(context.Background(), batch); err != nil || n != len(batch) {
			b.Fatalf("WriteMetrics = %d, %v", n, err)
		}
	}
}
