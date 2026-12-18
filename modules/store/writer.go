// modules/store/writer.go
// Writer: validates and persists domain metrics and events, and closes events.
// Used by sentineld only; depends on modules/domain and the standard library.

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const (
	insertMetricSQL = `INSERT INTO metrics (ts, source, metric, labels_json, value) VALUES (?, ?, ?, ?, ?)`
	insertEventSQL  = `INSERT INTO events (type, severity, started_at, ended_at, labels_json, payload_json) ` +
		`VALUES (?, ?, ?, NULL, ?, ?)`
	closeEventSQL = `UPDATE events SET ended_at = ? WHERE id = ? AND ended_at IS NULL`

	// maxFutureSkew is how far ahead of the clock an end time may be.
	maxFutureSkew = time.Minute
)

// Writer writes metrics and events. It is safe for concurrent use. Get one
// with Store.Writer.
//
// Nothing is buffered: every call is committed before it returns. The daemon's
// sampling loop should group samples and call WriteMetrics once per tick.
type Writer struct {
	s  *Store
	mu sync.Mutex
}

// Writer returns a writer for s, or ErrReadOnly when s was opened read-only.
func (s *Store) Writer() (*Writer, error) {
	if s.readOnly {
		return nil, fmt.Errorf("store: writer for %q: %w", s.path, ErrReadOnly)
	}
	return &Writer{s: s}, nil
}

// metricRow is a metric already validated and encoded for insertion.
type metricRow struct {
	ts     int64
	source string
	metric string
	labels string
	value  float64
}

// WriteMetric validates and inserts one metric. An invalid metric is never
// dropped silently: the error wraps the matching domain error.
func (w *Writer) WriteMetric(ctx context.Context, m domain.Metric) error {
	row, err := encodeMetric(m)
	if err != nil {
		return fmt.Errorf("store: write metric: %w", err)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	st, err := w.s.stmts.get(ctx, insertMetricSQL)
	if err != nil {
		return err
	}
	if _, err := st.ExecContext(ctx, row.ts, row.source, row.metric, row.labels, row.value); err != nil {
		return fmt.Errorf("store: write metric: %w", err)
	}
	return nil
}

// WriteMetrics validates every metric first and then inserts them all in one
// transaction with a single prepared statement. If any element is invalid, or
// the insert fails, nothing is written and the count is 0.
func (w *Writer) WriteMetrics(ctx context.Context, ms []domain.Metric) (int, error) {
	if len(ms) == 0 {
		return 0, nil
	}
	rows := make([]metricRow, len(ms))
	for i, m := range ms {
		row, err := encodeMetric(m)
		if err != nil {
			return 0, fmt.Errorf("store: write metrics: element %d: %w", i, err)
		}
		rows[i] = row
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	tx, err := w.s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: write metrics: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op once committed

	st, err := tx.PrepareContext(ctx, insertMetricSQL)
	if err != nil {
		return 0, fmt.Errorf("store: write metrics: prepare: %w", err)
	}
	defer func() { _ = st.Close() }()

	for _, r := range rows {
		if _, err := st.ExecContext(ctx, r.ts, r.source, r.metric, r.labels, r.value); err != nil {
			return 0, fmt.Errorf("store: write metrics: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: write metrics: commit: %w", err)
	}
	return len(rows), nil
}

// WriteEvent validates and inserts an event, and returns its new ID. Events
// are created open, so e.EndedAt must be nil; close them with CloseEvent. The
// ID field of e is ignored.
func (w *Writer) WriteEvent(ctx context.Context, e domain.Event) (int64, error) {
	if err := validateEvent(e); err != nil {
		return 0, fmt.Errorf("store: write event: %w", err)
	}
	labels, err := encodeObject(e.Labels)
	if err != nil {
		return 0, fmt.Errorf("store: write event: labels: %w", err)
	}
	payload, err := encodeObject(e.Payload)
	if err != nil {
		return 0, fmt.Errorf("store: write event: payload: %w", err)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	st, err := w.s.stmts.get(ctx, insertEventSQL)
	if err != nil {
		return 0, err
	}
	res, err := st.ExecContext(ctx, e.Type, string(e.Severity), e.StartedAt.UTC().UnixMilli(), labels, payload)
	if err != nil {
		return 0, fmt.Errorf("store: write event: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("store: write event: last insert id: %w", err)
	}
	return id, nil
}

// CloseEvent sets the end time of an open event. It returns ErrNotFound when
// the event does not exist or is already closed, domain.ErrZeroTimestamp for a
// zero endedAt and domain.ErrFutureTimestamp when endedAt is more than one
// minute ahead of the clock.
func (w *Writer) CloseEvent(ctx context.Context, id int64, endedAt time.Time) error {
	if endedAt.IsZero() {
		return fmt.Errorf("store: close event %d: %w", id, domain.ErrZeroTimestamp)
	}
	if endedAt.After(w.s.now().Add(maxFutureSkew)) {
		return fmt.Errorf("store: close event %d: %w", id, domain.ErrFutureTimestamp)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	st, err := w.s.stmts.get(ctx, closeEventSQL)
	if err != nil {
		return err
	}
	res, err := st.ExecContext(ctx, endedAt.UTC().UnixMilli(), id)
	if err != nil {
		return fmt.Errorf("store: close event %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: close event %d: rows affected: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("store: close event %d (missing or already closed): %w", id, ErrNotFound)
	}
	return nil
}

// encodeMetric validates m and encodes it for insertion.
func encodeMetric(m domain.Metric) (metricRow, error) {
	if err := validateMetric(m); err != nil {
		return metricRow{}, err
	}
	labels, err := encodeObject(m.Labels)
	if err != nil {
		return metricRow{}, fmt.Errorf("labels: %w", err)
	}
	return metricRow{
		ts:     m.Timestamp.UTC().UnixMilli(),
		source: m.Source,
		metric: m.Metric,
		labels: labels,
		value:  m.Value,
	}, nil
}

// validateMetric uses domain.Metric.IsValid and reports which rule failed.
// SQLite stores NaN as NULL, which the NOT NULL column would reject with an
// obscure error, so non-finite values are refused here with a clear one.
func validateMetric(m domain.Metric) error {
	if !m.IsValid() {
		switch {
		case strings.TrimSpace(m.Source) == "":
			return domain.ErrEmptySource
		case strings.TrimSpace(m.Metric) == "":
			return domain.ErrEmptyMetric
		case m.Timestamp.IsZero():
			return domain.ErrZeroTimestamp
		}
		return errors.New("invalid metric")
	}
	if math.IsNaN(m.Value) || math.IsInf(m.Value, 0) {
		return fmt.Errorf("metric %q: value %v is not finite", m.Metric, m.Value)
	}
	return nil
}

// validateEvent uses domain.Event.IsValid, reports which rule failed and
// enforces that events are created open.
func validateEvent(e domain.Event) error {
	if !e.IsValid() {
		switch {
		case strings.TrimSpace(e.Type) == "":
			return domain.ErrEmptyEventType
		case !e.Severity.Valid():
			return fmt.Errorf("severity %q: %w", e.Severity, domain.ErrInvalidSeverity)
		case e.StartedAt.IsZero():
			return domain.ErrZeroTimestamp
		}
		return errors.New("invalid event")
	}
	if e.EndedAt != nil {
		return errors.New("events are created open: EndedAt must be nil, use CloseEvent")
	}
	return nil
}

// encodeObject encodes a labels or payload map as a JSON object. A nil or
// empty map becomes "{}", never "null".
func encodeObject[M ~map[string]V, V any](m M) (string, error) {
	if len(m) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(map[string]V(m))
	if err != nil {
		return "", err
	}
	return string(b), nil
}
