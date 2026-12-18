// modules/store/retention_test.go
// Tests for Prune: age limits, open events, batching, defaults and read-only stores.
// Used by go test only; depends on modules/store, modules/domain and the standard library.

package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

var pruneNow = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

// newPruneStore opens a store whose clock is fixed at pruneNow.
func newPruneStore(t *testing.T, opts ...Option) *Store {
	t.Helper()
	s, err := Open(t.TempDir()+"/telemetry.db", opts...)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	s.now = func() time.Time { return pruneNow }
	return s
}

// seedAgedMetrics writes old metrics ending 'age' days ago and returns how many.
func seedAgedMetrics(t *testing.T, s *Store, count, age int) {
	t.Helper()
	batch := make([]domain.Metric, count)
	for i := range batch {
		ts := pruneNow.Add(-days(age)).Add(time.Duration(i) * time.Millisecond)
		batch[i] = metricAt(ts, "s", fmt.Sprintf("m%d", age), float64(i))
	}
	if _, err := mustWriter(t, s).WriteMetrics(context.Background(), batch); err != nil {
		t.Fatalf("seed metrics: %v", err)
	}
}

func TestPruneDeletesOldMetrics(t *testing.T) {
	s := newPruneStore(t)
	seedAgedMetrics(t, s, 4, 40) // older than 30 days: deleted
	seedAgedMetrics(t, s, 3, 29) // newer than 30 days: kept
	seedAgedMetrics(t, s, 2, 1)

	stats, err := s.Prune(context.Background(), RetentionPolicy{MetricsMaxAge: days(30)})
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if stats.MetricsDeleted != 4 || stats.EventsDeleted != 0 {
		t.Errorf("stats = %+v, want 4 metrics and 0 events deleted", stats)
	}
	if got := mustCountMetrics(t, s); got != 5 {
		t.Errorf("CountMetrics = %d, want 5", got)
	}
	left, err := s.Reader().CountMetrics(context.Background(), MetricFilter{Metric: "m40"})
	if err != nil || left != 0 {
		t.Errorf("old metrics left = %d, %v; want 0", left, err)
	}
}

func TestPruneRespectsBatchSize(t *testing.T) {
	// With a batch of 2, 7 rows take 4 transactions (2+2+2+1); 6 rows take
	// 4 as well, the last one deleting nothing. Only the final state is checked.
	for _, old := range []int{0, 1, 2, 5, 6, 7} {
		t.Run(fmt.Sprintf("%d old rows", old), func(t *testing.T) {
			s := newPruneStore(t)
			seedAgedMetrics(t, s, old, 60)
			seedAgedMetrics(t, s, 3, 1)

			stats, err := s.Prune(context.Background(), RetentionPolicy{MetricsMaxAge: days(30), BatchSize: 2})
			if err != nil {
				t.Fatalf("Prune: %v", err)
			}
			if stats.MetricsDeleted != int64(old) {
				t.Errorf("MetricsDeleted = %d, want %d", stats.MetricsDeleted, old)
			}
			if got := mustCountMetrics(t, s); got != 3 {
				t.Errorf("CountMetrics = %d, want 3 recent rows left", got)
			}
		})
	}
}

func TestPruneUsesStoreBatchSizeByDefault(t *testing.T) {
	s := newPruneStore(t, WithBatchSize(2))
	seedAgedMetrics(t, s, 7, 60)

	stats, err := s.Prune(context.Background(), RetentionPolicy{MetricsMaxAge: days(30)})
	if err != nil || stats.MetricsDeleted != 7 {
		t.Errorf("Prune = %+v, %v; want 7 metrics deleted", stats, err)
	}
	if got := mustCountMetrics(t, s); got != 0 {
		t.Errorf("CountMetrics = %d, want 0", got)
	}
}

// seedAgedEvent writes an event that started startAge days ago and, when
// endAge >= 0, ended endAge days ago. It returns the event id.
func seedAgedEvent(t *testing.T, s *Store, startAge, endAge int) int64 {
	t.Helper()
	w := mustWriter(t, s)
	ctx := context.Background()
	id, err := w.WriteEvent(ctx, domain.Event{
		Type: "t", Severity: domain.SeverityInfo, StartedAt: pruneNow.Add(-days(startAge)),
	})
	if err != nil {
		t.Fatalf("seed event: %v", err)
	}
	if endAge >= 0 {
		if err := w.CloseEvent(ctx, id, pruneNow.Add(-days(endAge))); err != nil {
			t.Fatalf("close seed event: %v", err)
		}
	}
	return id
}

func TestPruneEventsKeepsOpenAndRecent(t *testing.T) {
	s := newPruneStore(t)
	openOld := seedAgedEvent(t, s, 400, -1)      // open for over a year: never deleted
	closedOld := seedAgedEvent(t, s, 200, 190)   // ended 190 days ago: deleted
	closedOlder := seedAgedEvent(t, s, 300, 100) // ended 100 days ago: deleted
	closedRecent := seedAgedEvent(t, s, 200, 10) // started long ago but ended recently: kept
	openRecent := seedAgedEvent(t, s, 1, -1)     // kept

	stats, err := s.Prune(context.Background(), RetentionPolicy{EventsMaxAge: days(90), BatchSize: 1})
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if stats.EventsDeleted != 2 || stats.MetricsDeleted != 0 {
		t.Errorf("stats = %+v, want 2 events and 0 metrics deleted", stats)
	}

	got, err := s.Reader().Events(context.Background(), EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]bool{openOld: true, closedRecent: true, openRecent: true}
	if len(got) != len(want) {
		t.Fatalf("events left = %v, want ids %v", eventIDs(got), want)
	}
	for _, e := range got {
		if !want[e.ID] {
			t.Errorf("event %d should have been deleted", e.ID)
		}
		delete(want, e.ID)
	}
	for id := range want {
		t.Errorf("event %d should have been kept", id)
	}
	_, _ = closedOld, closedOlder
}

func TestPruneNeverDeletesOpenEventsWhateverTheAge(t *testing.T) {
	s := newPruneStore(t)
	for i := 0; i < 5; i++ {
		seedAgedEvent(t, s, 1000+i, -1)
	}
	stats, err := s.Prune(context.Background(), RetentionPolicy{EventsMaxAge: time.Nanosecond, BatchSize: 2})
	if err != nil || stats.EventsDeleted != 0 {
		t.Errorf("Prune = %+v, %v; want nothing deleted", stats, err)
	}
	if got := mustCountEvents(t, s); got != 5 {
		t.Errorf("CountEvents = %d, want 5 open events left", got)
	}
}

func TestPruneZeroAgeKeepsEverything(t *testing.T) {
	s := newPruneStore(t)
	seedAgedMetrics(t, s, 3, 500)
	seedAgedEvent(t, s, 500, 400)

	stats, err := s.Prune(context.Background(), RetentionPolicy{})
	if err != nil || stats != (PruneStats{}) {
		t.Errorf("Prune with a zero policy = %+v, %v; want no deletions", stats, err)
	}
	if mustCountMetrics(t, s) != 3 || mustCountEvents(t, s) != 1 {
		t.Error("a zero policy deleted data; zero must mean 'keep forever'")
	}
}

func TestPruneMetricsAndEventsTogether(t *testing.T) {
	s := newPruneStore(t)
	seedAgedMetrics(t, s, 5, 45)
	seedAgedEvent(t, s, 200, 150)
	seedAgedEvent(t, s, 200, 120)

	stats, err := s.Prune(context.Background(), RetentionPolicy{
		MetricsMaxAge: days(30), EventsMaxAge: days(90), BatchSize: 2,
	})
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if want := (PruneStats{MetricsDeleted: 5, EventsDeleted: 2}); stats != want {
		t.Errorf("stats = %+v, want %+v", stats, want)
	}
}

func TestPruneReadOnlyStore(t *testing.T) {
	path := t.TempDir() + "/telemetry.db"
	rw, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := rw.Close(); err != nil {
		t.Fatal(err)
	}
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()

	_, err = ro.Prune(context.Background(), RetentionPolicy{MetricsMaxAge: days(1), EventsMaxAge: days(1)})
	if !errors.Is(err, ErrReadOnly) {
		t.Errorf("Prune on a read-only store: error = %v, want ErrReadOnly", err)
	}
}

func TestPruneCancelledContext(t *testing.T) {
	s := newPruneStore(t)
	seedAgedMetrics(t, s, 3, 60)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := s.Prune(ctx, RetentionPolicy{MetricsMaxAge: days(30)}); !errors.Is(err, context.Canceled) {
		t.Errorf("Prune error = %v, want context.Canceled", err)
	}
	if got := mustCountMetrics(t, s); got != 3 {
		t.Errorf("CountMetrics = %d, want 3: a cancelled Prune must not delete", got)
	}
}
