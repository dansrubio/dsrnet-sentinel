// modules/store/retention.go
// Retention: deletes old metrics and closed events in small batches.
// Called periodically by sentineld; depends on the standard library only.

package store

import (
	"context"
	"fmt"
	"time"
)

const (
	pruneMetricsSQL = `DELETE FROM metrics WHERE id IN (SELECT id FROM metrics WHERE ts < ? LIMIT ?)`
	pruneEventsSQL  = `DELETE FROM events WHERE id IN ` +
		`(SELECT id FROM events WHERE ended_at IS NOT NULL AND ended_at < ? LIMIT ?)`
)

// RetentionPolicy says how long data is kept. A MaxAge of 0 (or negative)
// keeps that kind of data forever: pruning never treats "no limit" as "delete
// everything".
type RetentionPolicy struct {
	MetricsMaxAge time.Duration // e.g. 30 * 24 * time.Hour
	EventsMaxAge  time.Duration // e.g. 90 * 24 * time.Hour
	BatchSize     int           // rows per transaction; 0 = the store's batch size (5000 by default)
}

// PruneStats reports how many rows Prune deleted.
type PruneStats struct {
	MetricsDeleted, EventsDeleted int64
}

// Prune deletes metrics whose timestamp is older than MetricsMaxAge, and
// closed events whose end time is older than EventsMaxAge. Open events are
// never deleted, whatever their age. Rows go in batches of BatchSize, one
// transaction per batch, so the write lock is never held for long. It returns
// ErrReadOnly on a read-only store. On error it returns the counts reached so
// far together with the error.
func (s *Store) Prune(ctx context.Context, p RetentionPolicy) (PruneStats, error) {
	var stats PruneStats
	if s.readOnly {
		return stats, fmt.Errorf("store: prune %q: %w", s.path, ErrReadOnly)
	}
	batch := p.BatchSize
	if batch <= 0 {
		batch = s.batchSize
	}
	now := s.now()

	var err error
	if p.MetricsMaxAge > 0 {
		stats.MetricsDeleted, err = s.pruneBatches(ctx, pruneMetricsSQL, now.Add(-p.MetricsMaxAge), batch)
		if err != nil {
			return stats, fmt.Errorf("store: prune metrics: %w", err)
		}
	}
	if p.EventsMaxAge > 0 {
		stats.EventsDeleted, err = s.pruneBatches(ctx, pruneEventsSQL, now.Add(-p.EventsMaxAge), batch)
		if err != nil {
			return stats, fmt.Errorf("store: prune events: %w", err)
		}
	}
	return stats, nil
}

// pruneBatches runs query repeatedly with the cutoff and batch size until a
// batch deletes fewer rows than batch. It returns the total deleted.
func (s *Store) pruneBatches(ctx context.Context, query string, cutoff time.Time, batch int) (int64, error) {
	st, err := s.stmts.get(ctx, query)
	if err != nil {
		return 0, err
	}
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		res, err := st.ExecContext(ctx, cutoff.UTC().UnixMilli(), batch)
		if err != nil {
			return total, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, err
		}
		total += n
		if n < int64(batch) {
			return total, nil
		}
	}
}
