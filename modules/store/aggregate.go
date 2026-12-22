// modules/store/aggregate.go
// Aggregate queries over metrics: bucket summaries, label groups, extremes and counter deltas.
// Used by modules/stats; depends on modules/domain and the standard library.

package store

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

var groupLabelRE = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// MetricBucketQuery selects per-bucket aggregates of one source and metric,
// optionally grouped by one label.
type MetricBucketQuery struct {
	Source     string
	Metric     string
	GroupLabel string        // label key; "" groups every row together
	Since      time.Time     // ts >= Since; zero = no lower bound
	Until      time.Time     // ts <  Until; zero = no upper bound
	Bucket     time.Duration // positive multiple of a millisecond
}

// MetricBucket is the aggregate of the matching metrics in one UTC bucket.
type MetricBucket struct {
	Start time.Time
	Group string
	Count int64
	Sum   float64
	Avg   float64
	Min   float64
	Max   float64
}

// MetricGroupQuery selects whole-range aggregates of one source and metric,
// optionally grouped by one label.
type MetricGroupQuery struct {
	Source     string
	Metric     string
	GroupLabel string
	Since      time.Time
	Until      time.Time
}

// MetricGroup is the aggregate of the matching metrics of one label value.
type MetricGroup struct {
	Group string
	Count int64
	Sum   float64
	Avg   float64
	Min   float64
	Max   float64
}

// MetricExtremeQuery selects the single highest or lowest metric sample.
type MetricExtremeQuery struct {
	Source string
	Metric string
	Since  time.Time
	Until  time.Time
	Lowest bool
}

// CounterBucketQuery selects the positive deltas of a cumulative counter,
// grouped by UTC bucket and label.
type CounterBucketQuery struct {
	Source     string
	Metric     string
	GroupLabel string
	Since      time.Time
	Until      time.Time
	Bucket     time.Duration
}

// CounterBucket is the sum of the positive counter deltas in one bucket.
type CounterBucket struct {
	Start time.Time
	Group string
	Delta float64
}

// MetricBuckets aggregates metrics into buckets of q.Bucket size. Rows are
// ordered by Start ascending and then Group ascending. The result is never nil.
func (r *Reader) MetricBuckets(ctx context.Context, q MetricBucketQuery) ([]MetricBucket, error) {
	if err := validateGroupQuery(q.Source, q.Metric, q.GroupLabel); err != nil {
		return nil, err
	}
	if err := validateBucket(q.Bucket); err != nil {
		return nil, err
	}
	if err := validateWindow(q.Since, q.Until); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ms := q.Bucket.Milliseconds()
	expr := groupExpr(q.GroupLabel)
	where, wargs := aggregateWhere(q.Source, q.Metric, q.Since, q.Until)
	query := "SELECT (ts / ?) * ? AS bucket, " + expr + " AS grp, " +
		"COUNT(*), SUM(value), AVG(value), MIN(value), MAX(value) FROM metrics" +
		where + " GROUP BY 1, 2 ORDER BY 1 ASC, 2 ASC"
	args := append([]any{ms, ms}, wargs...)

	rows, err := r.query(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("store: metric buckets: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MetricBucket, 0)
	for rows.Next() {
		var bucketMS int64
		var b MetricBucket
		if err := rows.Scan(&bucketMS, &b.Group, &b.Count, &b.Sum, &b.Avg, &b.Min, &b.Max); err != nil {
			return nil, fmt.Errorf("store: scan metric bucket: %w", err)
		}
		b.Start = time.UnixMilli(bucketMS).UTC()
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: metric buckets: %w", err)
	}
	return out, nil
}

// MetricGroups aggregates metrics over the whole window, grouped by one label.
// Rows are ordered by Group ascending. The result is never nil.
func (r *Reader) MetricGroups(ctx context.Context, q MetricGroupQuery) ([]MetricGroup, error) {
	if err := validateGroupQuery(q.Source, q.Metric, q.GroupLabel); err != nil {
		return nil, err
	}
	if err := validateWindow(q.Since, q.Until); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	expr := groupExpr(q.GroupLabel)
	where, args := aggregateWhere(q.Source, q.Metric, q.Since, q.Until)
	query := "SELECT " + expr + " AS grp, COUNT(*), SUM(value), AVG(value), MIN(value), MAX(value) " +
		"FROM metrics" + where + " GROUP BY 1 ORDER BY 1 ASC"

	rows, err := r.query(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("store: metric groups: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MetricGroup, 0)
	for rows.Next() {
		var g MetricGroup
		if err := rows.Scan(&g.Group, &g.Count, &g.Sum, &g.Avg, &g.Min, &g.Max); err != nil {
			return nil, fmt.Errorf("store: scan metric group: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: metric groups: %w", err)
	}
	return out, nil
}

// ExtremeMetric returns the sample with the highest value (or the lowest when
// q.Lowest is set). Ties go to the oldest sample. The boolean is false when no
// sample matches.
func (r *Reader) ExtremeMetric(ctx context.Context, q MetricExtremeQuery) (domain.Metric, bool, error) {
	if q.Source == "" {
		return domain.Metric{}, false, fmt.Errorf("store: extreme metric: source is required")
	}
	if q.Metric == "" {
		return domain.Metric{}, false, fmt.Errorf("store: extreme metric: metric is required")
	}
	if err := validateWindow(q.Since, q.Until); err != nil {
		return domain.Metric{}, false, err
	}
	if err := ctx.Err(); err != nil {
		return domain.Metric{}, false, err
	}
	order := "DESC"
	if q.Lowest {
		order = "ASC"
	}
	where, args := aggregateWhere(q.Source, q.Metric, q.Since, q.Until)
	query := "SELECT ts, source, metric, labels_json, value FROM metrics" + where +
		" ORDER BY value " + order + ", ts ASC, id ASC LIMIT 1"

	rows, err := r.query(ctx, query, args)
	if err != nil {
		return domain.Metric{}, false, fmt.Errorf("store: extreme metric: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return domain.Metric{}, false, fmt.Errorf("store: extreme metric: %w", err)
		}
		return domain.Metric{}, false, nil
	}
	var (
		ts     int64
		labels string
		m      domain.Metric
	)
	if err := rows.Scan(&ts, &m.Source, &m.Metric, &labels, &m.Value); err != nil {
		return domain.Metric{}, false, fmt.Errorf("store: scan extreme metric: %w", err)
	}
	m.Timestamp = time.UnixMilli(ts).UTC()
	if m.Labels, err = decodeLabels(labels); err != nil {
		return domain.Metric{}, false, fmt.Errorf("store: extreme metric labels: %w", err)
	}
	if err := rows.Err(); err != nil {
		return domain.Metric{}, false, fmt.Errorf("store: extreme metric: %w", err)
	}
	return m, true, nil
}

// CounterBuckets sums the positive differences between consecutive samples of
// a cumulative counter, grouped by bucket and label. Counter resets (a lower
// value) add nothing and become the new reference. The first sample inside the
// window has no previous sample, so its traffic is not counted. Rows are
// ordered by Start ascending and then Group ascending. The result is never nil.
func (r *Reader) CounterBuckets(ctx context.Context, q CounterBucketQuery) ([]CounterBucket, error) {
	if err := validateGroupQuery(q.Source, q.Metric, q.GroupLabel); err != nil {
		return nil, err
	}
	if err := validateBucket(q.Bucket); err != nil {
		return nil, err
	}
	if err := validateWindow(q.Since, q.Until); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ms := q.Bucket.Milliseconds()
	expr := groupExpr(q.GroupLabel)
	where, wargs := aggregateWhere(q.Source, q.Metric, q.Since, q.Until)
	query := "WITH ordered AS (SELECT ts, value, " + expr + " AS grp, " +
		"LAG(value) OVER (PARTITION BY " + expr + " ORDER BY ts ASC, id ASC) AS prev " +
		"FROM metrics" + where + " AND value >= 0) " +
		"SELECT (ts / ?) * ? AS bucket, grp, " +
		"SUM(CASE WHEN prev IS NOT NULL AND value >= prev THEN value - prev ELSE 0 END) AS delta " +
		"FROM ordered GROUP BY 1, 2 HAVING delta > 0 ORDER BY 1 ASC, 2 ASC"
	args := append(wargs, ms, ms)

	rows, err := r.query(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("store: counter buckets: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CounterBucket, 0)
	for rows.Next() {
		var bucketMS int64
		var b CounterBucket
		if err := rows.Scan(&bucketMS, &b.Group, &b.Delta); err != nil {
			return nil, fmt.Errorf("store: scan counter bucket: %w", err)
		}
		b.Start = time.UnixMilli(bucketMS).UTC()
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: counter buckets: %w", err)
	}
	return out, nil
}

func validateGroupQuery(source, metric, group string) error {
	if source == "" {
		return fmt.Errorf("store: aggregate query: source is required")
	}
	if metric == "" {
		return fmt.Errorf("store: aggregate query: metric is required")
	}
	if group != "" && !groupLabelRE.MatchString(group) {
		return fmt.Errorf("store: aggregate query: invalid group label %q", group)
	}
	return nil
}

func validateBucket(bucket time.Duration) error {
	if bucket < time.Millisecond || bucket%time.Millisecond != 0 {
		return fmt.Errorf("store: aggregate query: bucket must be a positive whole number of milliseconds")
	}
	return nil
}

func validateWindow(since, until time.Time) error {
	if !since.IsZero() && !until.IsZero() && until.Before(since) {
		return fmt.Errorf("store: aggregate query: until is before since")
	}
	return nil
}

func groupExpr(label string) string {
	if label == "" {
		return "''"
	}
	return "COALESCE(CAST(json_extract(labels_json, '$.\"" + label + "\"') AS TEXT), '')"
}

func aggregateWhere(source, metric string, since, until time.Time) (string, []any) {
	where := " WHERE source = ? AND metric = ?"
	args := []any{source, metric}
	if !since.IsZero() {
		where += " AND ts >= ?"
		args = append(args, since.UTC().UnixMilli())
	}
	if !until.IsZero() {
		where += " AND ts < ?"
		args = append(args, until.UTC().UnixMilli())
	}
	return where, args
}
