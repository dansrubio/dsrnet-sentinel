// modules/usage/usage.go
// Per-interface data usage computed from the cumulative rx_bytes and tx_bytes counters in the store.
// Used by modules/report and the sentinel CLI; depends on modules/domain, modules/store and the standard library only.

// Package usage derives how many bytes each network interface moved from the
// cumulative counters that the sampler stores as metrics (Source "iface",
// Metric "rx_bytes" and "tx_bytes", label "iface").
//
// Usage is the sum of the positive differences between consecutive samples of
// a counter. It never uses the rx_rate and tx_rate metrics.
//
// Known limits, both inherent to reading only the metrics table:
//
//   - Counter resets. When a counter goes down (a reboot, or an interface that
//     was re-created) the difference is skipped, and the new value becomes the
//     reference for the next one. Whatever was transferred between the last
//     sample before the reset and the first one after it is lost. Counting it
//     exactly needs the boot id stored with each sample, which is planned for a
//     later schema migration.
//   - Window edges. The first sample inside a window has no earlier sample in
//     the window to compare with, so the traffic between the last sample before
//     the window and that one is not counted.
//
// Counters are stored as float64 and converted with math.Round. Counters are
// whole numbers, and a float64 holds every whole number up to 2^53 exactly, so
// no precision is lost below 9 PiB.
package usage

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

const (
	metricSource = "iface"
	metricRx     = "rx_bytes"
	metricTx     = "tx_bytes"
	labelIface   = "iface"
)

// Period is the length of the window that Query looks at.
type Period string

// Supported periods.
const (
	PeriodDay   Period = "day"
	PeriodMonth Period = "month"
)

// Valid reports whether p is PeriodDay or PeriodMonth.
func (p Period) Valid() bool { return p == PeriodDay || p == PeriodMonth }

// Bucket is the usage of one interface during one UTC day.
type Bucket struct {
	Start    time.Time `json:"start"` // UTC midnight that starts the day
	End      time.Time `json:"end"`   // Start + 24h, exclusive
	Iface    string    `json:"iface"`
	RxBytes  uint64    `json:"rx_bytes"`
	TxBytes  uint64    `json:"tx_bytes"`
	Complete bool      `json:"complete"` // false while End is in the future
}

// Result is the usage over a half-open window [From, To).
type Result struct {
	Period  Period    `json:"period"`
	From    time.Time `json:"from"`     // inclusive, UTC
	To      time.Time `json:"to"`       // exclusive, UTC
	Iface   string    `json:"iface"`    // "" = all interfaces
	TotalRx uint64    `json:"total_rx"` // sum over every bucket
	TotalTx uint64    `json:"total_tx"`
	Buckets []Bucket  `json:"buckets"` // by Start, then Iface; days and interfaces without data are omitted
}

// Projection extrapolates the usage of the current month to its end.
type Projection struct {
	Period      Period    `json:"period"`
	AsOf        time.Time `json:"as_of"`
	MonthStart  time.Time `json:"month_start"`
	MonthEnd    time.Time `json:"month_end"`
	SpentRx     uint64    `json:"spent_rx"`
	SpentTx     uint64    `json:"spent_tx"`
	DaysElapsed float64   `json:"days_elapsed"` // fractional days from MonthStart to AsOf
	DaysInMonth float64   `json:"days_in_month"`
	ProjRx      uint64    `json:"proj_rx"` // 0 when DaysElapsed is 0
	ProjTx      uint64    `json:"proj_tx"`
}

// Query returns the usage of the current day (PeriodDay) or of the current
// month (PeriodMonth) of now, whole: the window is [DayStart, +1 day) or
// [MonthStart, +1 month). iface limits the result to one interface; "" covers
// them all, with one bucket per interface and day.
//
// A window without samples is not an error: the result has zero totals and no
// buckets.
func Query(ctx context.Context, reader *store.Reader, period Period, iface string, now time.Time) (Result, error) {
	if !period.Valid() {
		return Result{}, fmt.Errorf("usage: invalid period %q", period)
	}
	now = now.UTC()
	var from, to time.Time
	if period == PeriodDay {
		from = domain.DayStart(now)
		to = from.AddDate(0, 0, 1)
	} else {
		from = domain.MonthStart(now)
		to = from.AddDate(0, 1, 0)
	}
	return compute(ctx, reader, period, iface, from, to, now)
}

// RangeQuery is like Query over the explicit half-open window [from, to).
//
// The window is used as given, not rounded to day or month boundaries: rounding
// "to" down would make a window such as [MonthStart, now], the one ProjectMonth
// needs, empty. Result.From and Result.To report the window used. Buckets are
// always whole UTC days, so the first and last of them may be only partly
// inside the window; Complete tells whether the day is over, not whether the
// window covers all of it.
func RangeQuery(ctx context.Context, reader *store.Reader, period Period, iface string, from, to time.Time) (Result, error) {
	if !period.Valid() {
		return Result{}, fmt.Errorf("usage: invalid period %q", period)
	}
	from, to = from.UTC(), to.UTC()
	if to.Before(from) {
		return Result{}, fmt.Errorf("usage: range ends (%s) before it starts (%s)", to.Format(time.RFC3339), from.Format(time.RFC3339))
	}
	return compute(ctx, reader, period, iface, from, to, time.Now().UTC())
}

// ProjectTotals extrapolates already accumulated month-to-date totals to the
// end of the month of now. It lets callers that already queried the month
// reuse those totals instead of scanning the store again.
func ProjectTotals(spentRx, spentTx uint64, now time.Time) Projection {
	now = now.UTC()
	start := domain.MonthStart(now)
	end := start.AddDate(0, 1, 0)
	p := Projection{
		Period:      PeriodMonth,
		AsOf:        now,
		MonthStart:  start,
		MonthEnd:    end,
		SpentRx:     spentRx,
		SpentTx:     spentTx,
		DaysElapsed: now.Sub(start).Hours() / 24,
		DaysInMonth: end.Sub(start).Hours() / 24,
	}
	if p.DaysElapsed > 0 {
		p.ProjRx = project(p.SpentRx, p.DaysElapsed, p.DaysInMonth)
		p.ProjTx = project(p.SpentTx, p.DaysElapsed, p.DaysInMonth)
	}
	return p
}

// ProjectMonth extrapolates the usage of the month of now to its end: what was
// spent from the start of the month until now, divided by the days elapsed and
// multiplied by the days in the month. With nothing elapsed (now is exactly the
// start of the month) the projection is zero.
func ProjectMonth(ctx context.Context, reader *store.Reader, iface string, now time.Time) (Projection, error) {
	now = now.UTC()
	start := domain.MonthStart(now)

	res, err := compute(ctx, reader, PeriodMonth, iface, start, now, now)
	if err != nil {
		return Projection{}, err
	}
	return ProjectTotals(res.TotalRx, res.TotalTx, now), nil
}

// project returns spent / elapsed * total, rounded. elapsed must be positive.
func project(spent uint64, elapsed, total float64) uint64 {
	v := math.Round(float64(spent) / elapsed * total)
	if v >= math.MaxUint64 { // 2^64 is not representable as a uint64
		return math.MaxUint64
	}
	return uint64(v)
}

// dayIface identifies one bucket while the samples are being summed.
type dayIface struct {
	day   time.Time
	iface string
}

// compute sums the counter differences of every interface in [from, to) and
// groups them by day. now only decides Bucket.Complete.
func compute(ctx context.Context, reader *store.Reader, period Period, iface string, from, to, now time.Time) (Result, error) {
	res := Result{
		Period:  period,
		From:    from,
		To:      to,
		Iface:   iface,
		Buckets: []Bucket{},
	}
	if !from.Before(to) {
		return res, nil
	}

	sums := make(map[dayIface]*Bucket)
	for _, counter := range []string{metricRx, metricTx} {
		samples, err := reader.LatestMetrics(ctx, store.MetricFilter{
			Source: metricSource,
			Metric: counter,
			Since:  from,
			Until:  to,
		})
		if err != nil {
			return Result{}, fmt.Errorf("usage: read %s: %w", counter, err)
		}
		addDeltas(sums, samples, counter == metricRx, iface, now)
	}

	for _, b := range sums {
		res.TotalRx += b.RxBytes
		res.TotalTx += b.TxBytes
		res.Buckets = append(res.Buckets, *b)
	}
	sort.Slice(res.Buckets, func(i, j int) bool {
		a, b := res.Buckets[i], res.Buckets[j]
		if !a.Start.Equal(b.Start) {
			return a.Start.Before(b.Start)
		}
		return a.Iface < b.Iface
	})
	return res, nil
}

// addDeltas walks the samples of one counter, interface by interface in time
// order, and adds each non-negative difference to the bucket of the day of the
// later sample. When rx is true the counter is rx_bytes, otherwise tx_bytes.
func addDeltas(sums map[dayIface]*Bucket, samples []domain.Metric, rx bool, iface string, now time.Time) {
	byIface := make(map[string][]domain.Metric)
	for _, m := range samples {
		name, ok := m.Labels[labelIface]
		if !ok || name == "" || (iface != "" && name != iface) {
			continue
		}
		byIface[name] = append(byIface[name], m)
	}

	for name, series := range byIface {
		// The store returns samples by time, but not in a defined order for equal times.
		sort.SliceStable(series, func(i, j int) bool { return series[i].Timestamp.Before(series[j].Timestamp) })

		var prev uint64
		havePrev := false
		for _, m := range series {
			cur, ok := counterValue(m.Value)
			if !ok {
				continue // NaN, infinite or negative: not a counter reading
			}
			if havePrev && cur >= prev {
				if delta := cur - prev; delta > 0 {
					bucketFor(sums, m.Timestamp, name, now).add(rx, delta)
				}
			}
			// A lower value is a reset: no delta, and cur becomes the reference.
			prev, havePrev = cur, true
		}
	}
}

// add adds n bytes to the rx or tx side of b, saturating instead of wrapping.
func (b *Bucket) add(rx bool, n uint64) {
	side := &b.TxBytes
	if rx {
		side = &b.RxBytes
	}
	if *side > math.MaxUint64-n {
		*side = math.MaxUint64
		return
	}
	*side += n
}

// bucketFor returns the bucket of iface for the day of ts, creating it.
func bucketFor(sums map[dayIface]*Bucket, ts time.Time, iface string, now time.Time) *Bucket {
	day := domain.DayStart(ts.UTC())
	key := dayIface{day: day, iface: iface}
	if b, ok := sums[key]; ok {
		return b
	}
	end := day.AddDate(0, 0, 1)
	b := &Bucket{Start: day, End: end, Iface: iface, Complete: !end.After(now)}
	sums[key] = b
	return b
}

// counterValue converts a stored counter to a whole number of bytes.
func counterValue(v float64) (uint64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	r := math.Round(v)
	if r >= math.MaxUint64 {
		return math.MaxUint64, true
	}
	return uint64(r), true
}
