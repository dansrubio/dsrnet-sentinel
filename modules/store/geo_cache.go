// modules/store/geo_cache.go
// Geo cache: lazily-expiring payload rows keyed by "self" or an explicit IP.
// Used by modules/geo (through the daemon and the CLI); depends on the standard library only.

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	geoCacheGetSQL = `SELECT payload_json, expires_at FROM geo_cache WHERE key = ?`
	geoCachePutSQL = `INSERT INTO geo_cache (key, payload_json, expires_at) VALUES (?, ?, ?) ` +
		`ON CONFLICT(key) DO UPDATE SET payload_json = excluded.payload_json, expires_at = excluded.expires_at`
	geoCacheDeleteExpiredSQL = `DELETE FROM geo_cache WHERE expires_at <= ?`
)

// GeoCacheGet returns the cached payload for key when a row exists and has not
// expired at now. A missing or expired row is not an error: it returns
// ok=false. Expiry is lazy on read; expired rows are removed by
// Writer.GeoCacheDeleteExpired, not here.
func (r *Reader) GeoCacheGet(ctx context.Context, key string, now time.Time) (
	payload string, expiresAt time.Time, ok bool, err error,
) {
	if err := ctx.Err(); err != nil {
		return "", time.Time{}, false, err
	}
	st, err := r.s.stmts.get(ctx, geoCacheGetSQL)
	if err != nil {
		return "", time.Time{}, false, err
	}
	var (
		rawPayload string
		rawExpires int64
	)
	err = st.QueryRowContext(ctx, key).Scan(&rawPayload, &rawExpires)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, false, nil
	}
	if err != nil {
		return "", time.Time{}, false, fmt.Errorf("store: geo cache get %q: %w", key, err)
	}
	if rawExpires <= now.UTC().UnixMilli() {
		return "", time.Time{}, false, nil
	}
	return rawPayload, time.UnixMilli(rawExpires).UTC(), true, nil
}

// GeoCachePut stores payload under key, replacing any previous row. An empty
// key or payload is rejected. expiresAt is persisted as unix millis UTC.
func (w *Writer) GeoCachePut(ctx context.Context, key, payload string, expiresAt time.Time) error {
	if key == "" {
		return errors.New("store: geo cache put: empty key")
	}
	if payload == "" {
		return errors.New("store: geo cache put: empty payload")
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	st, err := w.s.stmts.get(ctx, geoCachePutSQL)
	if err != nil {
		return err
	}
	if _, err := st.ExecContext(ctx, key, payload, expiresAt.UTC().UnixMilli()); err != nil {
		return fmt.Errorf("store: geo cache put %q: %w", key, err)
	}
	return nil
}

// GeoCacheDeleteExpired deletes every row expired at or before now and
// returns how many rows were removed.
func (w *Writer) GeoCacheDeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	st, err := w.s.stmts.get(ctx, geoCacheDeleteExpiredSQL)
	if err != nil {
		return 0, err
	}
	res, err := st.ExecContext(ctx, now.UTC().UnixMilli())
	if err != nil {
		return 0, fmt.Errorf("store: geo cache delete expired: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: geo cache delete expired: rows affected: %w", err)
	}
	return n, nil
}
