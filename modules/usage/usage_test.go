// modules/usage/usage_test.go
// Tests for usage accounting: deltas, counter resets, buckets, filters, ranges and the month projection.
// Used by go test only; depends on modules/domain, modules/store and the standard library.

package usage

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

func at(day, hour, min int) time.Time {
	return time.Date(2026, 12, day, hour, min, 0, 0, time.UTC)
}

// sample builds one counter reading of an interface.
func sample(ts time.Time, metric, iface string, v float64) domain.Metric {
	return domain.Metric{Timestamp: ts, Source: "iface", Metric: metric, Labels: domain.Labels{"iface": iface}, Value: v}
}

// readerWith seeds a store with ms, then returns a reader over it opened read-only.
func readerWith(t *testing.T, ms ...domain.Metric) *store.Reader {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.db")

	rw, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	w, err := rw.Writer()
	if err != nil {
		t.Fatalf("writer: %v", err)
	}
	if len(ms) > 0 {
		if _, err := w.WriteMetrics(context.Background(), ms); err != nil {
			t.Fatalf("write metrics: %v", err)
		}
	}
	if err := rw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	ro, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatalf("open read-only: %v", err)
	}
	t.Cleanup(func() { _ = ro.Close() })
	return ro.Reader()
}

func TestPeriodValid(t *testing.T) {
	for p, want := range map[Period]bool{PeriodDay: true, PeriodMonth: true, "": false, "week": false, "Day": false} {
		if got := p.Valid(); got != want {
			t.Errorf("Period(%q).Valid() = %v, want %v", p, got, want)
		}
	}
}

// dayFixture: eth0 and wlan0 on 19 December. The eth0 sample of the day before
// (100) must not be used as the reference of the first sample of the day.
func dayFixture(t *testing.T) *store.Reader {
	return readerWith(t,
		sample(at(18, 23, 0), "rx_bytes", "eth0", 100),
		sample(at(19, 1, 0), "rx_bytes", "eth0", 1000),
		sample(at(19, 2, 0), "rx_bytes", "eth0", 1500),
		sample(at(19, 3, 0), "rx_bytes", "eth0", 1800),
		sample(at(19, 1, 0), "tx_bytes", "eth0", 100),
		sample(at(19, 2, 0), "tx_bytes", "eth0", 150),
		sample(at(19, 3, 0), "tx_bytes", "eth0", 170),
		sample(at(19, 1, 0), "rx_bytes", "wlan0", 10),
		sample(at(19, 2, 0), "rx_bytes", "wlan0", 20),
		sample(at(19, 3, 0), "rx_bytes", "wlan0", 35),
		sample(at(19, 1, 0), "tx_bytes", "wlan0", 1),
		sample(at(19, 2, 0), "tx_bytes", "wlan0", 2),
		sample(at(19, 3, 0), "tx_bytes", "wlan0", 4),
	)
}

func TestQueryDay(t *testing.T) {
	now := at(19, 15, 0)
	res, err := Query(context.Background(), dayFixture(t), PeriodDay, "", now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Period != PeriodDay || !res.From.Equal(at(19, 0, 0)) || !res.To.Equal(at(20, 0, 0)) {
		t.Errorf("window = %s [%v, %v), want day [19 00:00, 20 00:00)", res.Period, res.From, res.To)
	}
	// eth0: rx 500+300, tx 50+20; wlan0: rx 10+15, tx 1+2.
	if res.TotalRx != 825 || res.TotalTx != 73 {
		t.Errorf("totals = rx %d / tx %d, want 825 / 73", res.TotalRx, res.TotalTx)
	}
	if len(res.Buckets) != 2 {
		t.Fatalf("buckets = %+v, want one per interface", res.Buckets)
	}
	want := []Bucket{
		{Start: at(19, 0, 0), End: at(20, 0, 0), Iface: "eth0", RxBytes: 800, TxBytes: 70, Complete: false},
		{Start: at(19, 0, 0), End: at(20, 0, 0), Iface: "wlan0", RxBytes: 25, TxBytes: 3, Complete: false},
	}
	for i, w := range want {
		if got := res.Buckets[i]; got != w {
			t.Errorf("bucket %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestQueryCompleteFlag(t *testing.T) {
	r := dayFixture(t)
	res, err := Query(context.Background(), r, PeriodDay, "eth0", at(19, 23, 59))
	if err != nil || res.Buckets[0].Complete {
		t.Errorf("a day that is not over must not be complete: %+v, %v", res.Buckets, err)
	}
	// "now" past the end of the day: the window moves to the next day, so look at the month instead.
	res, err = Query(context.Background(), r, PeriodMonth, "eth0", at(20, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Buckets) != 1 || !res.Buckets[0].Complete {
		t.Errorf("buckets = %+v, want one complete bucket once the day has ended", res.Buckets)
	}
}

func TestQueryCounterReset(t *testing.T) {
	// 100 -> 200 counts 100; 200 -> 50 is a reset and counts nothing; 50 -> 120 counts 70.
	r := readerWith(t,
		sample(at(19, 1, 0), "rx_bytes", "eth0", 100),
		sample(at(19, 2, 0), "rx_bytes", "eth0", 200),
		sample(at(19, 3, 0), "rx_bytes", "eth0", 50),
		sample(at(19, 4, 0), "rx_bytes", "eth0", 120),
	)
	res, err := Query(context.Background(), r, PeriodDay, "", at(19, 5, 0))
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalRx != 170 {
		t.Errorf("TotalRx = %d, want exactly 170 (a reset is neither counted nor negative)", res.TotalRx)
	}
	if len(res.Buckets) != 1 || res.Buckets[0].RxBytes != 170 || res.Buckets[0].TxBytes != 0 {
		t.Errorf("buckets = %+v", res.Buckets)
	}
}

func TestQueryUnchangedCounterMakesNoBucket(t *testing.T) {
	r := readerWith(t,
		sample(at(19, 1, 0), "rx_bytes", "eth0", 500),
		sample(at(19, 2, 0), "rx_bytes", "eth0", 500),
	)
	res, err := Query(context.Background(), r, PeriodDay, "", at(19, 5, 0))
	if err != nil || len(res.Buckets) != 0 || res.TotalRx != 0 {
		t.Errorf("result = %+v, %v, want no buckets for an idle interface", res, err)
	}
}

func TestQueryIfaceFilter(t *testing.T) {
	r := dayFixture(t)
	now := at(19, 15, 0)

	res, err := Query(context.Background(), r, PeriodDay, "eth0", now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Iface != "eth0" || len(res.Buckets) != 1 || res.Buckets[0].Iface != "eth0" {
		t.Errorf("filtered buckets = %+v, want eth0 only", res.Buckets)
	}
	if res.TotalRx != 800 || res.TotalTx != 70 {
		t.Errorf("filtered totals = %d / %d, want 800 / 70", res.TotalRx, res.TotalTx)
	}

	all, err := Query(context.Background(), r, PeriodDay, "", now)
	if err != nil {
		t.Fatal(err)
	}
	if all.TotalRx != 825 || all.TotalTx != 73 || all.Iface != "" {
		t.Errorf("aggregate = %+v, want both interfaces summed", all)
	}

	none, err := Query(context.Background(), r, PeriodDay, "nope0", now)
	if err != nil || len(none.Buckets) != 0 || none.TotalRx != 0 {
		t.Errorf("unknown iface = %+v, %v, want an empty result", none, err)
	}
}

func TestQueryMonthBucketsPerDay(t *testing.T) {
	r := readerWith(t,
		sample(at(3, 10, 0), "rx_bytes", "eth0", 0),
		sample(at(3, 11, 0), "rx_bytes", "eth0", 100),
		sample(at(5, 10, 0), "rx_bytes", "eth0", 300), // 200, counted on the 5th
		sample(at(5, 11, 0), "rx_bytes", "eth0", 350),
		sample(at(3, 11, 0), "tx_bytes", "eth0", 7),
		sample(at(3, 10, 0), "tx_bytes", "eth0", 5),
		// Outside the month: must not be seen.
		sample(time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC), "rx_bytes", "eth0", 1),
		sample(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "rx_bytes", "eth0", 99999),
	)
	res, err := Query(context.Background(), r, PeriodMonth, "", at(19, 15, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !res.From.Equal(at(1, 0, 0)) || !res.To.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("window = [%v, %v), want December", res.From, res.To)
	}
	if len(res.Buckets) != 2 {
		t.Fatalf("buckets = %+v, want the 3rd and the 5th only (the 4th has no data)", res.Buckets)
	}
	d3, d5 := res.Buckets[0], res.Buckets[1]
	if !d3.Start.Equal(at(3, 0, 0)) || !d3.End.Equal(at(4, 0, 0)) || d3.RxBytes != 100 || d3.TxBytes != 2 || !d3.Complete {
		t.Errorf("day 3 = %+v", d3)
	}
	if !d5.Start.Equal(at(5, 0, 0)) || d5.RxBytes != 250 || d5.TxBytes != 0 || !d5.Complete {
		t.Errorf("day 5 = %+v", d5)
	}
	if res.TotalRx != 350 || res.TotalTx != 2 {
		t.Errorf("totals = %d / %d, want 350 / 2", res.TotalRx, res.TotalTx)
	}
}

func TestQueryOrdersBucketsByStartThenIface(t *testing.T) {
	r := readerWith(t,
		sample(at(2, 1, 0), "rx_bytes", "wlan0", 0), sample(at(2, 2, 0), "rx_bytes", "wlan0", 5),
		sample(at(2, 1, 0), "rx_bytes", "eth0", 0), sample(at(2, 2, 0), "rx_bytes", "eth0", 5),
		sample(at(1, 1, 0), "rx_bytes", "wlan0", 0), sample(at(1, 2, 0), "rx_bytes", "wlan0", 5),
	)
	res, err := Query(context.Background(), r, PeriodMonth, "", at(19, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range res.Buckets {
		got = append(got, b.Start.Format("02")+b.Iface)
	}
	if want := []string{"01wlan0", "02eth0", "02wlan0"}; len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestQueryEmptyWindow(t *testing.T) {
	r := readerWith(t)
	for _, p := range []Period{PeriodDay, PeriodMonth} {
		res, err := Query(context.Background(), r, p, "", at(19, 15, 0))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if res.TotalRx != 0 || res.TotalTx != 0 || len(res.Buckets) != 0 || res.Buckets == nil {
			t.Errorf("%s: result = %+v, want zero totals and an empty, non-nil bucket list", p, res)
		}
	}
}

func TestQueryRejectsInvalidPeriod(t *testing.T) {
	r := readerWith(t)
	for _, p := range []Period{"", "week", "DAY"} {
		if _, err := Query(context.Background(), r, p, "", at(19, 0, 0)); err == nil {
			t.Errorf("Query(%q) error = nil, want an error", p)
		}
		if _, err := RangeQuery(context.Background(), r, p, "", at(1, 0, 0), at(2, 0, 0)); err == nil {
			t.Errorf("RangeQuery(%q) error = nil, want an error", p)
		}
	}
}

func TestQueryUsesUTC(t *testing.T) {
	// 21:00 on the 18th in Havana (UTC-4) is 01:00 on the 19th in UTC.
	loc := time.FixedZone("CUT", -4*3600)
	res, err := Query(context.Background(), dayFixture(t), PeriodDay, "eth0", time.Date(2026, 12, 18, 21, 0, 0, 0, loc))
	if err != nil {
		t.Fatal(err)
	}
	if !res.From.Equal(at(19, 0, 0)) || res.From.Location() != time.UTC || res.To.Location() != time.UTC {
		t.Errorf("window = [%v, %v), want the UTC day of the 19th", res.From, res.To)
	}
	for _, b := range res.Buckets {
		if b.Start.Location() != time.UTC || b.End.Location() != time.UTC {
			t.Errorf("bucket %+v is not in UTC", b)
		}
	}
}

func TestRangeQuery(t *testing.T) {
	r := readerWith(t,
		sample(at(3, 10, 0), "rx_bytes", "eth0", 0),
		sample(at(3, 11, 0), "rx_bytes", "eth0", 100),
		sample(at(5, 10, 0), "rx_bytes", "eth0", 300),
		sample(at(7, 10, 0), "rx_bytes", "eth0", 1000),
	)
	from, to := at(4, 0, 0), at(7, 0, 0)
	res, err := RangeQuery(context.Background(), r, PeriodMonth, "", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if !res.From.Equal(from) || !res.To.Equal(to) {
		t.Errorf("window = [%v, %v), want the one given", res.From, res.To)
	}
	// Only the sample of the 5th is inside [4th, 7th): nothing to compare it with.
	if res.TotalRx != 0 || len(res.Buckets) != 0 {
		t.Errorf("result = %+v, want nothing: one sample has no delta", res)
	}

	res, err = RangeQuery(context.Background(), r, PeriodDay, "", at(3, 0, 0), at(8, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	// 3rd: 100; 5th: 200; 7th: 700.
	if res.TotalRx != 1000 || len(res.Buckets) != 3 {
		t.Errorf("result = %+v, want 1000 bytes in three day buckets", res)
	}

	// The end is exclusive.
	res, err = RangeQuery(context.Background(), r, PeriodDay, "", at(3, 0, 0), at(7, 10, 0))
	if err != nil || res.TotalRx != 300 {
		t.Errorf("exclusive end: total = %d, %v, want 300 (sample at 7th 10:00 excluded)", res.TotalRx, err)
	}

	if _, err := RangeQuery(context.Background(), r, PeriodDay, "", to, from); err == nil {
		t.Error("RangeQuery with to before from: error = nil, want an error")
	}
	empty, err := RangeQuery(context.Background(), r, PeriodDay, "", from, from)
	if err != nil || len(empty.Buckets) != 0 {
		t.Errorf("empty range = %+v, %v", empty, err)
	}
}

// monthFixture has 40 samples every six hours from 1 December 00:00 to 10
// December 18:00: rx grows 100 and tx 10 per sample.
func monthFixture(t *testing.T) *store.Reader {
	var ms []domain.Metric
	for k := 0; k < 40; k++ {
		ts := at(1, 0, 0).Add(time.Duration(k) * 6 * time.Hour)
		ms = append(ms,
			sample(ts, "rx_bytes", "eth0", float64(k*100)),
			sample(ts, "tx_bytes", "eth0", float64(k*10)),
		)
	}
	return readerWith(t, ms...)
}

func TestProjectMonth(t *testing.T) {
	now := at(11, 0, 0) // ten full days into a 31-day month
	p, err := ProjectMonth(context.Background(), monthFixture(t), "", now)
	if err != nil {
		t.Fatal(err)
	}
	if p.SpentRx != 3900 || p.SpentTx != 390 {
		t.Errorf("spent = %d / %d, want 3900 / 390", p.SpentRx, p.SpentTx)
	}
	if p.DaysElapsed != 10 || p.DaysInMonth != 31 {
		t.Errorf("days = %v of %v, want 10 of 31", p.DaysElapsed, p.DaysInMonth)
	}
	if p.ProjRx != 12090 || p.ProjTx != 1209 { // 3900/10*31 and 390/10*31
		t.Errorf("projection = %d / %d, want 12090 / 1209", p.ProjRx, p.ProjTx)
	}
	if p.Period != PeriodMonth || !p.AsOf.Equal(now) || !p.MonthStart.Equal(at(1, 0, 0)) ||
		!p.MonthEnd.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("projection metadata = %+v", p)
	}
}

func TestProjectMonthFractionalDays(t *testing.T) {
	now := at(6, 12, 0) // 5.5 days in; samples to then: k = 0..21 -> 21 deltas
	p, err := ProjectMonth(context.Background(), monthFixture(t), "eth0", now)
	if err != nil {
		t.Fatal(err)
	}
	if p.DaysElapsed != 5.5 {
		t.Errorf("DaysElapsed = %v, want 5.5", p.DaysElapsed)
	}
	if p.SpentRx != 2100 {
		t.Fatalf("SpentRx = %d, want 2100", p.SpentRx)
	}
	if want := uint64(math.Round(2100 / 5.5 * 31)); p.ProjRx != want {
		t.Errorf("ProjRx = %d, want %d", p.ProjRx, want)
	}
}

func TestProjectMonthAtMonthStart(t *testing.T) {
	// now is exactly the start of the month: nothing has elapsed, so no division by zero.
	p, err := ProjectMonth(context.Background(), monthFixture(t), "", at(1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if p.DaysElapsed != 0 || p.ProjRx != 0 || p.ProjTx != 0 || p.SpentRx != 0 {
		t.Errorf("projection = %+v, want zero elapsed, spent and projected", p)
	}
	if p.DaysInMonth != 31 {
		t.Errorf("DaysInMonth = %v, want 31", p.DaysInMonth)
	}
}

func TestProjectMonthLengths(t *testing.T) {
	r := readerWith(t)
	tests := []struct {
		now  time.Time
		days float64
	}{
		{time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC), 28},
		{time.Date(2028, 2, 10, 0, 0, 0, 0, time.UTC), 29},
		{time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC), 30},
		{time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), 31},
	}
	for _, tt := range tests {
		p, err := ProjectMonth(context.Background(), r, "", tt.now)
		if err != nil || p.DaysInMonth != tt.days {
			t.Errorf("%s: DaysInMonth = %v, %v, want %v", tt.now.Format("2006-01"), p.DaysInMonth, err, tt.days)
		}
	}
}

func TestCounterValue(t *testing.T) {
	tests := []struct {
		in   float64
		want uint64
		ok   bool
	}{
		{0, 0, true},
		{1499.6, 1500, true},
		{1 << 53, 1 << 53, true},
		{-1, 0, false},
		{math.NaN(), 0, false},
		{math.Inf(1), 0, false},
		{math.Inf(-1), 0, false},
		{1e30, math.MaxUint64, true},
	}
	for _, tt := range tests {
		got, ok := counterValue(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("counterValue(%v) = %d, %v, want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestProjectSaturates(t *testing.T) {
	if got := project(math.MaxUint64, 0.001, 31); got != math.MaxUint64 {
		t.Errorf("project overflow = %d, want MaxUint64", got)
	}
}

func TestSamplesWithoutIfaceLabelAreIgnored(t *testing.T) {
	noLabel := domain.Metric{Timestamp: at(19, 1, 0), Source: "iface", Metric: "rx_bytes", Labels: domain.Labels{"other": "x"}, Value: 1}
	later := noLabel
	later.Timestamp, later.Value = at(19, 2, 0), 9999
	r := readerWith(t, noLabel, later)
	res, err := Query(context.Background(), r, PeriodDay, "", at(19, 5, 0))
	if err != nil || res.TotalRx != 0 || len(res.Buckets) != 0 {
		t.Errorf("result = %+v, %v, want samples without an iface label ignored", res, err)
	}
}

func TestOtherSourcesAndMetricsAreIgnored(t *testing.T) {
	rate := sample(at(19, 1, 0), "rx_rate", "eth0", 0)
	rate2 := sample(at(19, 2, 0), "rx_rate", "eth0", 5000)
	other := sample(at(19, 1, 0), "rx_bytes", "eth0", 0)
	other.Source = "other"
	other2 := other
	other2.Timestamp, other2.Value = at(19, 2, 0), 77
	r := readerWith(t, rate, rate2, other, other2)
	res, err := Query(context.Background(), r, PeriodDay, "", at(19, 5, 0))
	if err != nil || res.TotalRx != 0 || res.TotalTx != 0 {
		t.Errorf("result = %+v, %v, want rates and other sources ignored", res, err)
	}
}

func TestConcurrentQueries(t *testing.T) {
	r := dayFixture(t)
	now := at(19, 15, 0)

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := Query(context.Background(), r, PeriodDay, "", now)
			if err == nil && (res.TotalRx != 825 || res.TotalTx != 73) {
				err = fmt.Errorf("concurrent query: totals %d / %d, want 825 / 73", res.TotalRx, res.TotalTx)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}
