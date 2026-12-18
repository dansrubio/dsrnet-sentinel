// modules/store/reader.go
// Reader: filtered queries and counts over stored metrics and events.
// Used by sentinel (read-only) and sentineld; depends on modules/domain and the standard library.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const (
	selectMetricsSQL = `SELECT ts, source, metric, labels_json, value FROM metrics`
	countMetricsSQL  = `SELECT COUNT(*) FROM metrics`
	selectEventsSQL  = `SELECT id, type, severity, started_at, ended_at, labels_json, payload_json FROM events`
	countEventsSQL   = `SELECT COUNT(*) FROM events`
)

// MetricFilter selects metrics. Zero values mean "no restriction".
type MetricFilter struct {
	Source string    // exact match; "" = any
	Metric string    // exact match; "" = any
	Since  time.Time // ts >= Since; zero = no lower bound
	Until  time.Time // ts <  Until; zero = no upper bound
	Limit  int       // 0 = no limit; applied after ORDER BY
	Desc   bool      // if true, ORDER BY ts DESC
}

// EventFilter selects events. Zero values mean "no restriction".
type EventFilter struct {
	Type     string          // exact match; "" = any
	Severity domain.Severity // exact match; "" = any
	Since    time.Time       // started_at >= Since; zero = no lower bound
	Until    time.Time       // started_at <  Until; zero = no upper bound
	OpenOnly bool            // ended_at IS NULL
	Limit    int             // 0 = no limit
}

// Reader runs queries against a store. It is safe for concurrent use and
// holds no mutable state. Get one with Store.Reader.
type Reader struct {
	s *Store
}

// Reader returns a reader for s. It works on both read-write and read-only
// stores.
func (s *Store) Reader() *Reader { return &Reader{s: s} }

// LatestMetrics returns the metrics that match f, ordered by timestamp
// ascending (ties by insertion order), or descending when f.Desc is set.
// The limit is applied after the ordering, so with f.Desc and f.Limit > 0 the
// result holds the most recent rows, newest first. The result is never nil and
// every Labels map is non-nil.
func (r *Reader) LatestMetrics(ctx context.Context, f MetricFilter) ([]domain.Metric, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	where, args := metricWhere(f)
	order := " ORDER BY ts ASC, id ASC"
	if f.Desc {
		order = " ORDER BY ts DESC, id DESC"
	}
	query, args := withLimit(selectMetricsSQL+where+order, args, f.Limit)

	rows, err := r.query(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("store: query metrics: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]domain.Metric, 0)
	for rows.Next() {
		var (
			ts     int64
			labels string
			m      domain.Metric
		)
		if err := rows.Scan(&ts, &m.Source, &m.Metric, &labels, &m.Value); err != nil {
			return nil, fmt.Errorf("store: scan metric: %w", err)
		}
		m.Timestamp = time.UnixMilli(ts).UTC()
		if m.Labels, err = decodeLabels(labels); err != nil {
			return nil, fmt.Errorf("store: metric labels: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: query metrics: %w", err)
	}
	return out, nil
}

// Events returns the events that match f ordered by start time ascending
// (ties by insertion order). Open events have a nil EndedAt; closed ones have
// an EndedAt in UTC. The result is never nil, and every Labels and Payload map
// is non-nil. Numbers in a payload come back as float64 (JSON decoding).
func (r *Reader) Events(ctx context.Context, f EventFilter) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	where, args := eventWhere(f)
	query, args := withLimit(selectEventsSQL+where+" ORDER BY started_at ASC, id ASC", args, f.Limit)

	rows, err := r.query(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("store: query events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]domain.Event, 0)
	for rows.Next() {
		var (
			e               domain.Event
			severity        string
			startedAt       int64
			endedAt         sql.NullInt64
			labels, payload string
		)
		if err := rows.Scan(&e.ID, &e.Type, &severity, &startedAt, &endedAt, &labels, &payload); err != nil {
			return nil, fmt.Errorf("store: scan event: %w", err)
		}
		e.Severity = domain.Severity(severity)
		e.StartedAt = time.UnixMilli(startedAt).UTC()
		if endedAt.Valid {
			t := time.UnixMilli(endedAt.Int64).UTC()
			e.EndedAt = &t
		}
		if e.Labels, err = decodeLabels(labels); err != nil {
			return nil, fmt.Errorf("store: event %d labels: %w", e.ID, err)
		}
		if e.Payload, err = decodePayload(payload); err != nil {
			return nil, fmt.Errorf("store: event %d payload: %w", e.ID, err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: query events: %w", err)
	}
	return out, nil
}

// CountMetrics returns how many metrics match f. Limit and Desc are ignored.
func (r *Reader) CountMetrics(ctx context.Context, f MetricFilter) (int64, error) {
	where, args := metricWhere(f)
	n, err := r.count(ctx, countMetricsSQL+where, args)
	if err != nil {
		return 0, fmt.Errorf("store: count metrics: %w", err)
	}
	return n, nil
}

// CountEvents returns how many events match f. Limit is ignored.
func (r *Reader) CountEvents(ctx context.Context, f EventFilter) (int64, error) {
	where, args := eventWhere(f)
	n, err := r.count(ctx, countEventsSQL+where, args)
	if err != nil {
		return 0, fmt.Errorf("store: count events: %w", err)
	}
	return n, nil
}

// query runs a cached prepared statement. The context error is returned as is
// when ctx is already done.
func (r *Reader) query(ctx context.Context, query string, args []any) (*sql.Rows, error) {
	st, err := r.s.stmts.get(ctx, query)
	if err != nil {
		return nil, err
	}
	return st.QueryContext(ctx, args...)
}

func (r *Reader) count(ctx context.Context, query string, args []any) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	st, err := r.s.stmts.get(ctx, query)
	if err != nil {
		return 0, err
	}
	var n int64
	if err := st.QueryRowContext(ctx, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// metricWhere builds the WHERE clause (with a leading space, or empty) and its
// arguments. Only the conditions that are set appear, so the SQL text, and
// with it the prepared statement, depends only on which filters are in use.
func metricWhere(f MetricFilter) (string, []any) {
	var conds []string
	var args []any
	if f.Source != "" {
		conds, args = append(conds, "source = ?"), append(args, f.Source)
	}
	if f.Metric != "" {
		conds, args = append(conds, "metric = ?"), append(args, f.Metric)
	}
	if !f.Since.IsZero() {
		conds, args = append(conds, "ts >= ?"), append(args, f.Since.UTC().UnixMilli())
	}
	if !f.Until.IsZero() {
		conds, args = append(conds, "ts < ?"), append(args, f.Until.UTC().UnixMilli())
	}
	return joinConds(conds), args
}

func eventWhere(f EventFilter) (string, []any) {
	var conds []string
	var args []any
	if f.Type != "" {
		conds, args = append(conds, "type = ?"), append(args, f.Type)
	}
	if f.Severity != "" {
		conds, args = append(conds, "severity = ?"), append(args, string(f.Severity))
	}
	if !f.Since.IsZero() {
		conds, args = append(conds, "started_at >= ?"), append(args, f.Since.UTC().UnixMilli())
	}
	if !f.Until.IsZero() {
		conds, args = append(conds, "started_at < ?"), append(args, f.Until.UTC().UnixMilli())
	}
	if f.OpenOnly {
		conds = append(conds, "ended_at IS NULL")
	}
	return joinConds(conds), args
}

func joinConds(conds []string) string {
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conds, " AND ")
}

// withLimit appends a LIMIT clause when limit > 0.
func withLimit(query string, args []any, limit int) (string, []any) {
	if limit > 0 {
		return query + " LIMIT ?", append(args, limit)
	}
	return query, args
}

// decodeLabels parses labels_json. The result is never nil.
func decodeLabels(s string) (domain.Labels, error) {
	var l domain.Labels
	if err := json.Unmarshal([]byte(s), &l); err != nil {
		return nil, err
	}
	if l == nil { // the JSON text was "null"
		l = domain.Labels{}
	}
	return l, nil
}

// decodePayload parses payload_json. The result is never nil.
func decodePayload(s string) (map[string]any, error) {
	var p map[string]any
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return nil, err
	}
	if p == nil { // the JSON text was "null"
		p = map[string]any{}
	}
	return p, nil
}
