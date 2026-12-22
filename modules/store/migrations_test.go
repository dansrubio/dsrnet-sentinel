// modules/store/migrations_test.go
// Tests for loading, ordering and applying migrations, and for the schema.sql documentation copy.
// Used by go test only; depends on modules/store and the standard library.

package store

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadMigrationsEmbedded(t *testing.T) {
	ms, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	if len(ms) == 0 {
		t.Fatal("no embedded migrations")
	}
	if ms[0].Version != 1 {
		t.Errorf("first version = %d, want 1", ms[0].Version)
	}
	for i := 1; i < len(ms); i++ {
		if ms[i].Version <= ms[i-1].Version {
			t.Errorf("versions are not strictly ascending: %d then %d", ms[i-1].Version, ms[i].Version)
		}
	}
	for _, m := range ms {
		if strings.TrimSpace(m.SQL) == "" {
			t.Errorf("migration %d has empty SQL", m.Version)
		}
	}
}

func TestLoadMigrationsFrom(t *testing.T) {
	const sql = "CREATE TABLE t (id INTEGER);"
	tests := []struct {
		name     string
		fsys     fstest.MapFS
		versions []int // expected versions; nil when an error is expected
		wantErr  bool
	}{
		{
			name: "sorted ascending whatever the file order",
			fsys: fstest.MapFS{
				"migrations/0010_c.sql": {Data: []byte(sql)},
				"migrations/0002_b.sql": {Data: []byte(sql)},
				"migrations/0001_a.sql": {Data: []byte(sql)},
			},
			versions: []int{1, 2, 10},
		},
		{
			name: "non sql files and directories are ignored",
			fsys: fstest.MapFS{
				"migrations/0001_a.sql":      {Data: []byte(sql)},
				"migrations/README.md":       {Data: []byte("notes")},
				"migrations/sub/0002_b.sql":  {Data: []byte(sql)},
				"migrations/0003_c.sql.orig": {Data: []byte(sql)},
			},
			versions: []int{1},
		},
		{
			name: "duplicate version",
			fsys: fstest.MapFS{
				"migrations/0001_a.sql": {Data: []byte(sql)},
				"migrations/0001_b.sql": {Data: []byte(sql)},
			},
			wantErr: true,
		},
		{
			name: "empty after trimming",
			fsys: fstest.MapFS{
				"migrations/0001_a.sql": {Data: []byte(" \n\t\n")},
			},
			wantErr: true,
		},
		{
			name: "no numeric prefix",
			fsys: fstest.MapFS{
				"migrations/init.sql": {Data: []byte(sql)},
			},
			wantErr: true,
		},
		{
			name: "version zero",
			fsys: fstest.MapFS{
				"migrations/0000_a.sql": {Data: []byte(sql)},
			},
			wantErr: true,
		},
		{
			name:    "missing directory",
			fsys:    fstest.MapFS{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms, err := loadMigrationsFrom(tt.fsys)
			if tt.wantErr {
				if !errors.Is(err, ErrMigrationFailed) {
					t.Fatalf("error = %v, want ErrMigrationFailed", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("loadMigrationsFrom: %v", err)
			}
			var got []int
			for _, m := range ms {
				got = append(got, m.Version)
			}
			if len(got) != len(tt.versions) {
				t.Fatalf("versions = %v, want %v", got, tt.versions)
			}
			for i := range got {
				if got[i] != tt.versions[i] {
					t.Fatalf("versions = %v, want %v", got, tt.versions)
				}
			}
		})
	}
}

func TestLatestVersion(t *testing.T) {
	if got := latestVersion(nil); got != 0 {
		t.Errorf("latestVersion(nil) = %d, want 0", got)
	}
	ms := []Migration{{Version: 1}, {Version: 3}, {Version: 2}}
	if got := latestVersion(ms); got != 3 {
		t.Errorf("latestVersion = %d, want 3", got)
	}
}

func TestApplyMigrationsTwiceIsIdempotent(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	want := latestVersion(ms)

	for i := 1; i <= 2; i++ {
		if err := applyMigrations(ctx, s.db, ms); err != nil {
			t.Fatalf("applyMigrations call %d: %v", i, err)
		}
		if got, err := s.SchemaVersion(ctx); err != nil || got != want {
			t.Fatalf("after call %d SchemaVersion = %d, %v; want %d, nil", i, got, err, want)
		}
	}
	var rows int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_version`).Scan(&rows); err != nil || rows != 1 {
		t.Errorf("schema_version rows = %d, %v; want exactly 1", rows, err)
	}
}

func TestOpenTwiceIsIdempotent(t *testing.T) {
	path := t.TempDir() + "/telemetry.db"
	for i := 1; i <= 2; i++ {
		s, err := Open(path)
		if err != nil {
			t.Fatalf("Open call %d: %v", i, err)
		}
		if v, err := s.SchemaVersion(context.Background()); err != nil || v != latestMigrationVersion(t) {
			t.Fatalf("Open call %d: SchemaVersion = %d, %v", i, v, err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("Close call %d: %v", i, err)
		}
	}
}

func TestApplyMigrationsIncremental(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	next := latestVersion(ms) + 1
	extended := append(append([]Migration(nil), ms...), Migration{
		Version: next,
		SQL:     `CREATE TABLE extra (id INTEGER PRIMARY KEY);`,
	})

	if err := applyMigrations(ctx, s.db, extended); err != nil {
		t.Fatalf("applyMigrations: %v", err)
	}
	if got, _ := s.SchemaVersion(ctx); got != next {
		t.Errorf("SchemaVersion = %d, want %d", got, next)
	}
	if !tableExists(t, s.db, "extra") {
		t.Error("table from the new migration does not exist")
	}

	// The database is now newer than the original migration list.
	if err := applyMigrations(ctx, s.db, ms); !errors.Is(err, ErrSchemaTooNew) {
		t.Errorf("applyMigrations with older list: error = %v, want ErrSchemaTooNew", err)
	}
}

func TestApplyMigrationsFailureRollsBack(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	before := latestVersion(ms)
	broken := append(append([]Migration(nil), ms...), Migration{
		Version: before + 1,
		SQL:     `CREATE TABLE half_done (id INTEGER); THIS IS NOT SQL;`,
	})

	if err := applyMigrations(ctx, s.db, broken); !errors.Is(err, ErrMigrationFailed) {
		t.Fatalf("error = %v, want ErrMigrationFailed", err)
	}
	if got, _ := s.SchemaVersion(ctx); got != before {
		t.Errorf("SchemaVersion = %d after a failed migration, want %d", got, before)
	}
	if tableExists(t, s.db, "half_done") {
		t.Error("a failed migration left a table behind: the transaction was not rolled back")
	}
}

// schema.sql documents the schema; this guards against it drifting from the
// executable migrations. Blank lines are ignored so migrations can be
// concatenated freely; every non-empty line must match in order.
func TestSchemaDocMatchesMigrations(t *testing.T) {
	doc, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatalf("read schema.sql: %v", err)
	}
	ms, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	var bodies []string
	for _, m := range ms {
		bodies = append(bodies, stripHeader(m.SQL))
	}
	if a, b := normalizeSQL(stripHeader(string(doc))), normalizeSQL(strings.Join(bodies, "\n")); a != b {
		t.Errorf("schema.sql and the migrations differ after their 3-line headers;\n--- schema.sql ---\n%s\n--- migrations ---\n%s", a, b)
	}
}

// TestOpenUpgradesV1Database rewinds a current database to version 1 (drops
// geo_cache and the later metrics index) and checks that Open applies the
// pending migrations, that OpenReadOnly still works on the version 1 file,
// and that the latest version is reached afterwards.
func TestOpenUpgradesV1Database(t *testing.T) {
	path := t.TempDir() + "/telemetry.db"
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := s.db.Exec(`DROP TABLE geo_cache`); err != nil {
		t.Fatalf("drop geo_cache: %v", err)
	}
	if _, err := s.db.Exec(`DROP INDEX idx_metrics_ts`); err != nil {
		t.Fatalf("drop idx_metrics_ts: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE schema_version SET version = 1`); err != nil {
		t.Fatalf("rewind schema_version: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// A read-only open of a v1 database works and reports version 1.
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly on a v1 database: %v", err)
	}
	if v, err := ro.SchemaVersion(context.Background()); err != nil || v != 1 {
		t.Fatalf("read-only SchemaVersion = %d, %v; want 1, nil", v, err)
	}
	if err := ro.Close(); err != nil {
		t.Fatalf("read-only Close: %v", err)
	}

	up, err := Open(path)
	if err != nil {
		t.Fatalf("Open upgrade: %v", err)
	}
	defer up.Close()
	if v, err := up.SchemaVersion(context.Background()); err != nil || v != latestMigrationVersion(t) {
		t.Fatalf("upgraded SchemaVersion = %d, %v; want %d, nil", v, err, latestMigrationVersion(t))
	}
	if !tableExists(t, up.db, "geo_cache") {
		t.Error("geo_cache table missing after the v1 upgrade")
	}
	rows, err := up.db.Query(`PRAGMA index_list(metrics)`)
	if err != nil {
		t.Fatalf("index_list(metrics): %v", err)
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var (
			seq, unique, partial int
			name, origin         string
		)
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			t.Fatalf("scan index_list: %v", err)
		}
		if name == "idx_metrics_ts" {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("index_list rows: %v", err)
	}
	if !found {
		t.Error("idx_metrics_ts missing after the v1 upgrade")
	}
}

func normalizeSQL(s string) string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return strings.Join(lines, "\n")
}

func stripHeader(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.SplitN(s, "\n", 4)
	if len(lines) < 4 {
		return ""
	}
	return strings.TrimSpace(lines[3])
}
