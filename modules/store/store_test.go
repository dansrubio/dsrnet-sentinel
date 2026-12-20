// modules/store/store_test.go
// Tests for Open, OpenReadOnly, Close and the shared test helpers of the package.
// Used by go test only; depends on modules/store and the standard library.

package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newTestStore opens a fresh read-write store in a temporary directory.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "telemetry.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func latestMigrationVersion(t *testing.T) int {
	t.Helper()
	ms, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	return latestVersion(ms)
}

func tableExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var got string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&got)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	if err != nil {
		t.Fatalf("look for table %q: %v", name, err)
	}
	return true
}

func fileHash(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %q: %v", path, err)
	}
	return sha256.Sum256(data)
}

func TestOpenAppliesMigrations(t *testing.T) {
	// A nested, not yet existing directory also checks that Open creates it.
	path := filepath.Join(t.TempDir(), "a", "b", "telemetry.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	got, err := s.SchemaVersion(context.Background())
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if want := latestMigrationVersion(t); got != want {
		t.Errorf("SchemaVersion = %d, want %d", got, want)
	}
	if s.ReadOnly() {
		t.Error("ReadOnly() = true for a store opened with Open")
	}
	if s.Path() != path {
		t.Errorf("Path() = %q, want %q", s.Path(), path)
	}
	for _, table := range []string{"schema_version", "metrics", "events", "geo_cache"} {
		if !tableExists(t, s.db, table) {
			t.Errorf("table %q does not exist after Open", table)
		}
	}
}

func TestOpenUsesWALAndOptions(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "telemetry.db"), WithBusyTimeout(250*time.Millisecond), WithBatchSize(7))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	var mode string
	if err := s.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	var busy int
	if err := s.db.QueryRow(`PRAGMA busy_timeout`).Scan(&busy); err != nil {
		t.Fatalf("PRAGMA busy_timeout: %v", err)
	}
	if busy != 250 {
		t.Errorf("busy_timeout = %d, want 250", busy)
	}
	if s.batchSize != 7 {
		t.Errorf("batchSize = %d, want 7", s.batchSize)
	}
}

func TestOpenReopenKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := s.db.Exec(`INSERT INTO metrics (ts, source, metric, value) VALUES (1, 's', 'm', 1.5)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s, err = Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer s.Close()
	n, err := s.Reader().CountMetrics(context.Background(), MetricFilter{})
	if err != nil || n != 1 {
		t.Errorf("CountMetrics after reopen = %d, %v; want 1, nil", n, err)
	}
}

func TestOpenReadOnlyMissingDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "telemetry.db")
	s, err := OpenReadOnly(path)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("OpenReadOnly error = %v, want ErrNotFound", err)
	}
	if s != nil {
		t.Error("OpenReadOnly returned a store together with an error")
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("OpenReadOnly created the directory (stat error: %v)", err)
	}
}

func TestOpenReadOnlyEmptyFileIsNotFound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(path); !errors.Is(err, ErrNotFound) {
		t.Fatalf("OpenReadOnly on a file without schema_version: error = %v, want ErrNotFound", err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() != 0 {
		t.Errorf("OpenReadOnly modified the empty file (size %v, err %v)", fi, err)
	}
}

func TestOpenReadOnlyExistingDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	rw, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := rw.db.Exec(`INSERT INTO metrics (ts, source, metric, value) VALUES (1, 's', 'm', 1.5)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := rw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	before := fileHash(t, path)

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	if !ro.ReadOnly() {
		t.Error("ReadOnly() = false for a store opened with OpenReadOnly")
	}
	ctx := context.Background()
	if v, err := ro.SchemaVersion(ctx); err != nil || v != latestMigrationVersion(t) {
		t.Errorf("SchemaVersion = %d, %v; want %d, nil", v, err, latestMigrationVersion(t))
	}
	if n, err := ro.Reader().CountMetrics(ctx, MetricFilter{}); err != nil || n != 1 {
		t.Errorf("CountMetrics = %d, %v; want 1, nil", n, err)
	}
	if _, err := ro.Writer(); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Writer() error = %v, want ErrReadOnly", err)
	}
	if _, err := ro.Prune(ctx, RetentionPolicy{MetricsMaxAge: time.Hour}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Prune error = %v, want ErrReadOnly", err)
	}
	// Even a raw statement must be refused by SQLite itself.
	if _, err := ro.db.ExecContext(ctx, `DELETE FROM metrics`); err == nil {
		t.Error("raw DELETE succeeded on a read-only store")
	}
	if err := ro.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if after := fileHash(t, path); after != before {
		t.Error("the database file changed while it was open read-only")
	}
}

func TestOpenSchemaTooNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE schema_version SET version = ?`, latestMigrationVersion(t)+1); err != nil {
		t.Fatalf("bump schema_version: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if s, err := Open(path); !errors.Is(err, ErrSchemaTooNew) {
		if s != nil {
			_ = s.Close()
		}
		t.Errorf("Open error = %v, want ErrSchemaTooNew", err)
	}
	if s, err := OpenReadOnly(path); !errors.Is(err, ErrSchemaTooNew) {
		if s != nil {
			_ = s.Close()
		}
		t.Errorf("OpenReadOnly error = %v, want ErrSchemaTooNew", err)
	}
}

func TestOpenEmptyPath(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Error("Open with an empty path succeeded")
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "telemetry.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Prepare a statement so Close also has to release the cache.
	if _, err := s.Reader().CountMetrics(context.Background(), MetricFilter{}); err != nil {
		t.Fatalf("CountMetrics: %v", err)
	}
	for i := 1; i <= 3; i++ {
		if err := s.Close(); err != nil {
			t.Fatalf("Close call %d: %v", i, err)
		}
	}
	if _, err := s.SchemaVersion(context.Background()); err == nil {
		t.Error("SchemaVersion succeeded after Close")
	}
	if _, err := s.Reader().CountMetrics(context.Background(), MetricFilter{}); err == nil {
		t.Error("CountMetrics succeeded after Close")
	}
}

func TestBuildDSNEscapesPath(t *testing.T) {
	got := buildDSN("/tmp/a?b#c%d/x.db", []string{"mode=ro"})
	want := "file:/tmp/a%3fb%23c%25d/x.db?mode=ro"
	if got != want {
		t.Errorf("buildDSN = %q, want %q", got, want)
	}
	if got := buildDSN("x.db", nil); got != "file:x.db" {
		t.Errorf("buildDSN without query = %q, want %q", got, "file:x.db")
	}
}

func TestOpenPathWithSpecialCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "odd dir #1 ?x", "telemetry.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("database file not created at the requested path: %v", err)
	}
}
