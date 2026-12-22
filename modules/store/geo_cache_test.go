// modules/store/geo_cache_test.go
// Tests for the geo cache reads, upserts and expiry pruning.
// Used by go test only; depends on modules/store and the standard library.

package store

import (
	"context"
	"testing"
	"time"
)

func writerAndReader(t *testing.T) (*Writer, *Reader) {
	t.Helper()
	s := newTestStore(t)
	w, err := s.Writer()
	if err != nil {
		t.Fatalf("Writer: %v", err)
	}
	return w, s.Reader()
}

func TestGeoCachePutThenGet(t *testing.T) {
	w, r := writerAndReader(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	expires := now.Add(time.Hour)

	if err := w.GeoCachePut(ctx, "self", `{"ip":"203.0.113.7"}`, expires); err != nil {
		t.Fatalf("GeoCachePut: %v", err)
	}
	payload, gotExpires, ok, err := r.GeoCacheGet(ctx, "self", now)
	if err != nil {
		t.Fatalf("GeoCacheGet: %v", err)
	}
	if !ok {
		t.Fatal("GeoCacheGet ok = false, want true")
	}
	if payload != `{"ip":"203.0.113.7"}` {
		t.Errorf("payload = %q, want the stored JSON", payload)
	}
	if !gotExpires.Equal(expires) {
		t.Errorf("expiresAt = %v, want %v", gotExpires, expires)
	}
}

func TestGeoCacheGetMissingKey(t *testing.T) {
	_, r := writerAndReader(t)
	payload, expires, ok, err := r.GeoCacheGet(context.Background(), "nope", time.Now().UTC())
	if err != nil {
		t.Fatalf("GeoCacheGet: %v", err)
	}
	if ok || payload != "" || !expires.IsZero() {
		t.Errorf("got (%q, %v, %v), want miss", payload, expires, ok)
	}
}

func TestGeoCacheGetExpiredRow(t *testing.T) {
	w, r := writerAndReader(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := w.GeoCachePut(ctx, "self", `{}`, now.Add(-time.Minute)); err != nil {
		t.Fatalf("GeoCachePut: %v", err)
	}
	if _, _, ok, err := r.GeoCacheGet(ctx, "self", now); err != nil || ok {
		t.Errorf("expired row: ok = %v, err = %v; want false, nil", ok, err)
	}
	// Exactly at expiry also counts as expired (expires_at <= now).
	if err := w.GeoCachePut(ctx, "8.8.8.8", `{}`, now); err != nil {
		t.Fatalf("GeoCachePut: %v", err)
	}
	if _, _, ok, err := r.GeoCacheGet(ctx, "8.8.8.8", now); err != nil || ok {
		t.Errorf("row expiring now: ok = %v, err = %v; want false, nil", ok, err)
	}
}

func TestGeoCachePutUpserts(t *testing.T) {
	w, r := writerAndReader(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	first := now.Add(time.Hour)
	second := now.Add(2 * time.Hour)

	if err := w.GeoCachePut(ctx, "self", `{"v":1}`, first); err != nil {
		t.Fatalf("first Put: %v", err)
	}
	if err := w.GeoCachePut(ctx, "self", `{"v":2}`, second); err != nil {
		t.Fatalf("second Put: %v", err)
	}
	payload, expires, ok, err := r.GeoCacheGet(ctx, "self", now)
	if err != nil || !ok {
		t.Fatalf("Get: ok = %v, err = %v", ok, err)
	}
	if payload != `{"v":2}` || !expires.Equal(second) {
		t.Errorf("got (%q, %v), want (%q, %v)", payload, expires, `{"v":2}`, second)
	}
}

func TestGeoCacheDeleteExpired(t *testing.T) {
	w, _ := writerAndReader(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for key, exp := range map[string]time.Time{
		"old1": now.Add(-time.Hour),
		"old2": now.Add(-time.Second),
		"live": now.Add(time.Hour),
	} {
		if err := w.GeoCachePut(ctx, key, `{}`, exp); err != nil {
			t.Fatalf("Put %q: %v", key, err)
		}
	}
	n, err := w.GeoCacheDeleteExpired(ctx, now)
	if err != nil {
		t.Fatalf("GeoCacheDeleteExpired: %v", err)
	}
	if n != 2 {
		t.Fatalf("deleted = %d, want 2", n)
	}
	// A second call deletes nothing more.
	if n, err := w.GeoCacheDeleteExpired(ctx, now); err != nil || n != 0 {
		t.Errorf("second delete: n = %d, err = %v; want 0, nil", n, err)
	}
}

func TestGeoCachePutRejectsEmptyKeyOrPayload(t *testing.T) {
	w, _ := writerAndReader(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := w.GeoCachePut(ctx, "", `{}`, now); err == nil {
		t.Error("empty key: Put succeeded, want error")
	}
	if err := w.GeoCachePut(ctx, "self", "", now); err == nil {
		t.Error("empty payload: Put succeeded, want error")
	}
}

func TestGeoCacheSchemaIsMigrated(t *testing.T) {
	s := newTestStore(t)
	got, err := s.SchemaVersion(context.Background())
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if got < 2 {
		t.Errorf("SchemaVersion = %d, want at least 2 after migration 0002", got)
	}
	if want := latestMigrationVersion(t); got != want {
		t.Errorf("SchemaVersion = %d, want latest %d", got, want)
	}
	if !tableExists(t, s.db, "geo_cache") {
		t.Error("geo_cache table does not exist after Open")
	}
}
