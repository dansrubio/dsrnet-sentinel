// modules/store/store.go
// SQLite store: Open, OpenReadOnly, schema migrations, lifecycle and the prepared-statement cache.
// Used by sentineld (read-write) and sentinel (read-only); depends on modernc.org/sqlite and the standard library.

// Package store persists and retrieves domain metrics and events in SQLite.
// It holds no business logic: sampling, alerting and usage accounting live in
// other modules and only use the Writer and Reader exposed here.
//
// Concurrency model: sentineld is the only writer, sentinel opens the same
// file read-only from another process (WAL lets both work at once). A store
// opened with Open keeps a single connection, so every call made through the
// same Store (writes, reads and Prune) is serialized inside the process. This
// avoids SQLITE_BUSY between the Writer and Prune, and one connection is all a
// single-writer daemon needs. A store opened with OpenReadOnly uses the
// default connection pool.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

const (
	driverName         = "sqlite"
	defaultBusyTimeout = 5 * time.Second
	defaultBatchSize   = 5000
	readOnlyBusyMillis = 5000

	// createSchemaVersionSQL is the bootstrap that runs before any migration,
	// so that the current version can be read even on a brand new file.
	createSchemaVersionSQL = `CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL PRIMARY KEY)`
)

// Store is a handle to the telemetry database. Create it with Open or
// OpenReadOnly and release it with Close.
type Store struct {
	db        *sql.DB
	path      string
	readOnly  bool
	batchSize int              // default batch size of Prune
	now       func() time.Time // clock; replaced only by tests
	stmts     *stmtCache

	closeOnce sync.Once
	closeErr  error
}

type openOpts struct {
	busyTimeout time.Duration
	batchSize   int
}

// Option configures Open.
type Option func(*openOpts)

// WithBusyTimeout sets how long SQLite waits for a lock before failing.
// The default is 5s. Negative values are ignored.
func WithBusyTimeout(d time.Duration) Option {
	return func(o *openOpts) {
		if d >= 0 {
			o.busyTimeout = d
		}
	}
}

// WithBatchSize sets the default number of rows Prune deletes per transaction
// when RetentionPolicy.BatchSize is 0. The default is 5000. Values below 1 are
// ignored.
func WithBatchSize(n int) Option {
	return func(o *openOpts) {
		if n > 0 {
			o.batchSize = n
		}
	}
}

// Open opens the database at path for reading and writing, creating the file
// and its directory when needed, and applies the pending migrations. It
// returns ErrSchemaTooNew when the file was written by a newer binary.
func Open(path string, opts ...Option) (*Store, error) {
	o := openOpts{busyTimeout: defaultBusyTimeout, batchSize: defaultBatchSize}
	for _, opt := range opts {
		opt(&o)
	}
	if path == "" {
		return nil, errors.New("store: open: empty path")
	}
	ms, err := loadMigrations()
	if err != nil {
		return nil, err
	}
	//nolint:gosec // user data directory; 0o755 is required by the phase spec
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: create directory for %q: %w", path, err)
	}

	db, err := sql.Open(driverName, buildDSN(path, []string{
		"_pragma=journal_mode(WAL)",
		"_pragma=foreign_keys(1)",
		fmt.Sprintf("_pragma=busy_timeout(%d)", o.busyTimeout.Milliseconds()),
		"_pragma=synchronous(NORMAL)",
	}))
	if err != nil {
		return nil, fmt.Errorf("store: open %q: %w", path, err)
	}
	db.SetMaxOpenConns(1) // single connection: see the package comment

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open %q: %w", path, err)
	}
	if err := applyMigrations(ctx, db, ms); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open %q: %w", path, err)
	}
	return newStore(db, path, false, o.batchSize), nil
}

// OpenReadOnly opens an existing database without creating the file, running
// migrations or writing anything. It returns ErrNotFound when the file does
// not exist or has no schema_version, and ErrSchemaTooNew when the schema is
// newer than this binary understands.
func OpenReadOnly(path string) (*Store, error) {
	ms, err := loadMigrations()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("store: open read-only %q: %w", path, ErrNotFound)
		}
		return nil, fmt.Errorf("store: open read-only %q: %w", path, err)
	}

	db, err := sql.Open(driverName, buildDSN(path, []string{
		"mode=ro",
		"_pragma=query_only(1)",
		fmt.Sprintf("_pragma=busy_timeout(%d)", readOnlyBusyMillis),
	}))
	if err != nil {
		return nil, fmt.Errorf("store: open read-only %q: %w", path, err)
	}

	version, err := readSchemaVersion(context.Background(), db)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open read-only %q: %w", path, err)
	}
	if latest := latestVersion(ms); version > latest {
		_ = db.Close()
		return nil, fmt.Errorf("store: open read-only %q: schema version %d, binary supports %d: %w",
			path, version, latest, ErrSchemaTooNew)
	}
	return newStore(db, path, true, defaultBatchSize), nil
}

func newStore(db *sql.DB, path string, readOnly bool, batchSize int) *Store {
	return &Store{
		db:        db,
		path:      path,
		readOnly:  readOnly,
		batchSize: batchSize,
		now:       time.Now,
		stmts:     newStmtCache(db),
	}
}

// Close releases the prepared statements and the database. It is idempotent:
// later calls return the result of the first one.
func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = errors.Join(s.stmts.closeAll(), s.db.Close())
	})
	return s.closeErr
}

// Path returns the path of the database file.
func (s *Store) Path() string { return s.path }

// ReadOnly reports whether the store was opened with OpenReadOnly.
func (s *Store) ReadOnly() bool { return s.readOnly }

// SchemaVersion returns the schema version recorded in the database.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	v, err := readSchemaVersion(ctx, s.db)
	if err != nil {
		return 0, fmt.Errorf("store: schema version: %w", err)
	}
	return v, nil
}

// buildDSN returns a "file:" URI for path with the given query parameters.
// SQLite only needs '%', '?' and '#' escaped in the path part of a URI.
func buildDSN(path string, query []string) string {
	escaped := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(path))
	dsn := "file:" + escaped
	if len(query) > 0 {
		dsn += "?" + strings.Join(query, "&")
	}
	return dsn
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// readSchemaVersion returns the recorded schema version. It returns
// ErrNotFound when the schema_version table is missing or has no row.
func readSchemaVersion(ctx context.Context, q rowQuerier) (int, error) {
	var name string
	err := q.QueryRowContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'schema_version'`).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("table schema_version is missing: %w", ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("look for table schema_version: %w", err)
	}

	var version sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_version`).Scan(&version); err != nil {
		return 0, fmt.Errorf("read schema_version: %w", err)
	}
	if !version.Valid {
		return 0, fmt.Errorf("table schema_version is empty: %w", ErrNotFound)
	}
	return int(version.Int64), nil
}

// applyMigrations brings the database to the latest version of ms inside one
// transaction: it creates schema_version when missing (with version 0), then
// applies every migration newer than the recorded version in ascending order,
// recording the version after each one. On any failure nothing is changed.
func applyMigrations(ctx context.Context, db *sql.DB, ms []Migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: begin transaction: %w", ErrMigrationFailed, err)
	}
	defer func() { _ = tx.Rollback() }() // no-op once committed

	if _, err := tx.ExecContext(ctx, createSchemaVersionSQL); err != nil {
		return fmt.Errorf("%w: create schema_version: %w", ErrMigrationFailed, err)
	}
	current, err := readSchemaVersion(ctx, tx)
	if errors.Is(err, ErrNotFound) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version (version) VALUES (0)`); err != nil {
			return fmt.Errorf("%w: initialize schema_version: %w", ErrMigrationFailed, err)
		}
		current = 0
	} else if err != nil {
		return fmt.Errorf("%w: %w", ErrMigrationFailed, err)
	}

	if latest := latestVersion(ms); current > latest {
		return fmt.Errorf("schema version %d, binary supports %d: %w", current, latest, ErrSchemaTooNew)
	}

	for _, m := range ms {
		if m.Version <= current {
			continue
		}
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			return fmt.Errorf("%w: version %d: %w", ErrMigrationFailed, m.Version, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE schema_version SET version = ?`, m.Version); err != nil {
			return fmt.Errorf("%w: record version %d: %w", ErrMigrationFailed, m.Version, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%w: commit: %w", ErrMigrationFailed, err)
	}
	return nil
}

// stmtCache keeps prepared statements by SQL text for the hot paths. The
// filters of the Reader build a small, bounded set of distinct queries, so
// the cache does not grow without limit.
type stmtCache struct {
	db     *sql.DB
	mu     sync.Mutex
	stmts  map[string]*sql.Stmt
	closed bool
}

func newStmtCache(db *sql.DB) *stmtCache {
	return &stmtCache{db: db, stmts: make(map[string]*sql.Stmt)}
}

// get returns the prepared statement for query, preparing it on first use.
func (c *stmtCache) get(ctx context.Context, query string) (*sql.Stmt, error) {
	c.mu.Lock()
	st, ok := c.stmts[query]
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return nil, errStoreClosed
	}
	if ok {
		return st, nil
	}

	// Prepare outside the lock: it may wait for the connection.
	st, err := c.db.PrepareContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("store: prepare statement: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		_ = st.Close()
		return nil, errStoreClosed
	}
	if existing, ok := c.stmts[query]; ok { // another goroutine won the race
		_ = st.Close()
		return existing, nil
	}
	c.stmts[query] = st
	return st, nil
}

func (c *stmtCache) closeAll() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	var errs []error
	for q, st := range c.stmts {
		errs = append(errs, st.Close())
		delete(c.stmts, q)
	}
	return errors.Join(errs...)
}

var errStoreClosed = errors.New("store: closed")
