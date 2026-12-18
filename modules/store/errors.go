// modules/store/errors.go
// Sentinel errors of the store package.
// Used by sentineld and sentinel through errors.Is; depends only on the standard library.

package store

import "errors"

// Errors returned by the store. Call sites wrap them with context using
// fmt.Errorf("...: %w", err), so compare them with errors.Is.
var (
	// ErrNotFound means the requested row, file or schema does not exist.
	ErrNotFound = errors.New("store: not found")
	// ErrReadOnly means a write was attempted on a store opened read-only.
	ErrReadOnly = errors.New("store: read-only")
	// ErrSchemaTooNew means the database was written by a newer binary.
	ErrSchemaTooNew = errors.New("store: schema newer than binary")
	// ErrMigrationFailed means a migration could not be loaded or applied.
	ErrMigrationFailed = errors.New("store: migration failed")
)
