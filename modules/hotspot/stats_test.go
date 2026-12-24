// modules/hotspot/stats_test.go
// Unit tests for statistics downsampling, availability, parsing and traffic accounting.
// Used by `go test ./modules/hotspot`; depends on fake_test.go and the public hotspot API.
package hotspot

import (
	"context"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestParseRanges(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	for name, want := range map[string]time.Duration{
		"1h": time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "bogus": time.Hour,
	} {
		r := ParseRangeDuration(name, now)
		if !r.To.Equal(now) || r.Duration() != want {
			t.Errorf("ParseRangeDuration(%q) = %+v, want span %v", name, r, want)
		}
	}
	r, err := ParseCustomRange("2026-01-02 10:00", "2026-01-02 11:30", now)
	if err != nil || r.From.Hour() != 10 || r.To.Hour() != 11 || r.To.Minute() != 30 {
		t.Fatalf("custom range = %+v, %v", r, err)
	}
	r, err = ParseCustomRange("2026-01-02", "2026-01-03", now)
	if err != nil {
		t.Fatalf("date-only custom range: %v", err)
	}
	if r.To.Sub(r.From) != 48*time.Hour-time.Second {
		t.Fatalf("date-only range duration = %v", r.To.Sub(r.From))
	}
	if _, err := ParseCustomRange("2026-01-03", "2026-01-02", now); err == nil {
		t.Fatal("reversed range must fail")
	}
	if _, err := ParseCustomRange("not-a-date", "", now); err == nil {
		t.Fatal("invalid date must fail")
	}
	r, err = ParseCustomRange("", "", now)
	if err != nil || r.Duration() != 24*time.Hour {
		t.Fatalf("empty range should default to 24h: %+v, %v", r, err)
	}
}

func TestDownsampleTraffic(t *testing.T) {
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	var samples []TrafficSample
	for i := 0; i < 10; i++ {
		samples = append(samples, TrafficSample{
			TS:          base.Add(time.Duration(i) * time.Second),
			DownloadBPS: float64(i * 100), UploadBPS: float64(i * 10), Connected: i,
		})
	}
	series := DownsampleTraffic(samples, 3)
	if len(series.Timestamps) != 3 {
		t.Fatalf("bucket count = %d, want 3", len(series.Timestamps))
	}
	// 10 samples / 3 points -> bucket size 4: [0..3], [4..7], [8..9].
	if series.Timestamps[0] != base || series.Timestamps[1] != base.Add(4*time.Second) || series.Timestamps[2] != base.Add(8*time.Second) {
		t.Fatalf("timestamps = %v", series.Timestamps)
	}
	if series.Download[0] != 150 || series.Upload[0] != 15 {
		t.Fatalf("first bucket average = %v/%v, want 150/15", series.Download[0], series.Upload[0])
	}
	if series.Connected[0] != 3 || series.Connected[1] != 7 || series.Connected[2] != 9 {
		t.Fatalf("bucket connected = %v, want last sample of each bucket", series.Connected)
	}
	if empty := DownsampleTraffic(nil, 10); len(empty.Timestamps) != 0 {
		t.Fatalf("empty samples must produce empty series: %+v", empty)
	}
}

func TestAvailabilitySegments(t *testing.T) {
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	now := base.Add(30 * time.Minute)
	repo := newFakeRepo()
	logger := NewEventLogger(repo, func() time.Time { return now })
	stats := NewStatisticsManager(repo, logger, func() time.Time { return now })
	ctx := context.Background()

	add := func(ts time.Time, typ, sev, msg string) {
		if err := logger.Log(ctx, Event{TS: ts, Type: typ, Severity: sev, Message: msg}); err != nil {
			t.Fatalf("log event: %v", err)
		}
	}
	add(base, EvHotspotStarted, "info", "inicio")
	add(base.Add(10*time.Minute), EvHotspotStopped, "warning", "detenido inesperadamente")
	add(base.Add(20*time.Minute), EvHotspotStarted, "info", "reinicio manual")
	add(base.Add(25*time.Minute), EvHotspotRestarted, "info", "reinicio")

	report, err := stats.Availability(ctx, TimeRange{From: base, To: now})
	if err != nil {
		t.Fatalf("availability: %v", err)
	}
	if report.ActiveSeconds != 20*60 || report.InactiveSeconds != 10*60 {
		t.Fatalf("seconds active=%d inactive=%d, want 1200/600", report.ActiveSeconds, report.InactiveSeconds)
	}
	if report.Interruptions != 1 || report.Restarts != 1 {
		t.Fatalf("interruptions=%d restarts=%d, want 1/1", report.Interruptions, report.Restarts)
	}
	if len(report.Segments) != 4 {
		t.Fatalf("segments = %+v, want 4", report.Segments)
	}
	wantRunning := []bool{true, false, true, true}
	for i, seg := range report.Segments {
		if seg.Running != wantRunning[i] {
			t.Errorf("segment %d running=%v, want %v", i, seg.Running, wantRunning[i])
		}
		if !seg.End.After(seg.Start) {
			t.Errorf("segment %d is empty: %+v", i, seg)
		}
	}
}

func TestAvailabilityUnknownBeforeFirstEvent(t *testing.T) {
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	now := base.Add(15 * time.Minute)
	repo := newFakeRepo()
	logger := NewEventLogger(repo, func() time.Time { return now })
	stats := NewStatisticsManager(repo, logger, func() time.Time { return now })
	ctx := context.Background()
	if err := logger.Log(ctx, Event{TS: base.Add(5 * time.Minute), Type: EvHotspotStarted, Message: "inicio"}); err != nil {
		t.Fatal(err)
	}
	report, err := stats.Availability(ctx, TimeRange{From: base, To: now})
	if err != nil {
		t.Fatal(err)
	}
	if report.ActiveSeconds != 10*60 || report.InactiveSeconds != 0 {
		t.Fatalf("unknown prefix must stay untracked: active=%d inactive=%d", report.ActiveSeconds, report.InactiveSeconds)
	}
	// A range ending before now must clip the open segment.
	report, err = stats.Availability(ctx, TimeRange{From: base.Add(6 * time.Minute), To: base.Add(7 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if report.ActiveSeconds != 60 || len(report.Segments) != 1 {
		t.Fatalf("clipped availability = %+v", report)
	}
}

func TestTrafficAccountingResetsBaselineOnReconnect(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	clock := base
	repo := newFakeRepo()
	logger := NewEventLogger(repo, func() time.Time { return clock })
	mon := NewConnectionMonitor(repo, newFakeOS(), nil, logger, func() time.Time { return clock })
	// Reconnect accounting does not use interface counters; the monitor is exercised through Record.

	mac := "aa:bb:cc:dd:ee:01"
	dev := Device{MAC: mac, Connected: true, DownloadBytes: 100, UploadBytes: 20}
	sample := TrafficSample{TS: clock, DownloadBPS: 10, UploadBPS: 5, Connected: 1, Running: true}
	if err := mon.Record(ctx, sample, []Device{dev}); err != nil {
		t.Fatalf("record baseline: %v", err)
	}
	u := repo.usage[mac]
	if u.TotalDown != 0 || u.TotalUp != 0 {
		t.Fatalf("first observation must only seed baseline: %+v", u)
	}

	clock = base.Add(10 * time.Second)
	dev.DownloadBytes, dev.UploadBytes = 250, 70
	if err := mon.Record(ctx, sample, []Device{dev}); err != nil {
		t.Fatalf("record delta: %v", err)
	}
	u = repo.usage[mac]
	if u.TotalDown != 150 || u.TotalUp != 50 || u.DayDown != 150 || u.MonthUp != 50 {
		t.Fatalf("delta accounting = %+v", u)
	}
	if len(repo.devTraffic) != 1 || repo.devTraffic[0].DownBytes != 150 || repo.devTraffic[0].UpBytes != 50 {
		t.Fatalf("device traffic samples = %+v", repo.devTraffic)
	}

	// Disconnect drops the raw baseline.
	clock = base.Add(20 * time.Second)
	dev.Connected = false
	if err := mon.Record(ctx, sample, []Device{dev}); err != nil {
		t.Fatalf("record disconnect: %v", err)
	}
	// Reconnect with the same absolute counters must not count the previous baseline again.
	clock = base.Add(30 * time.Second)
	dev.Connected = true
	dev.DownloadBytes, dev.UploadBytes = 250, 70
	if err := mon.Record(ctx, sample, []Device{dev}); err != nil {
		t.Fatalf("record reconnect: %v", err)
	}
	if u = repo.usage[mac]; u.TotalDown != 150 || u.TotalUp != 50 {
		t.Fatalf("reconnect must not add stale delta: %+v", u)
	}
	if len(repo.devTraffic) != 1 {
		t.Fatalf("unexpected device samples after reconnect: %+v", repo.devTraffic)
	}
	// Next delta after reconnect is attributed normally.
	clock = base.Add(40 * time.Second)
	dev.DownloadBytes, dev.UploadBytes = 300, 80
	if err := mon.Record(ctx, sample, []Device{dev}); err != nil {
		t.Fatalf("record post-reconnect: %v", err)
	}
	if u = repo.usage[mac]; u.TotalDown != 200 || u.TotalUp != 60 {
		t.Fatalf("post-reconnect accounting = %+v", u)
	}
}

func TestDeviceUsageQuotaAndLimitsWithUsage(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	repo := newFakeRepo()
	logger := NewEventLogger(repo, func() time.Time { return now })
	mgr := NewBandwidthManager(repo, newFakeOS(), nil, logger, func() time.Time { return now })
	repo.usage["aa:bb:cc:dd:ee:01"] = DeviceUsage{
		MAC: "aa:bb:cc:dd:ee:01", MonthKey: "2026-01", DayKey: "2026-01-15",
		MonthDown: 600 << 20, MonthUp: 600 << 20, DayDown: 100 << 20, DayUp: 20 << 20,
	}
	bw := BandwidthConfig{GlobalQuotaGiB: 1}
	exceeded, used, err := mgr.QuotaStatus(ctx, bw)
	if err != nil {
		t.Fatalf("quota: %v", err)
	}
	if !exceeded || used < 1.0 {
		t.Fatalf("quota should be exceeded: exceeded=%v used=%v", exceeded, used)
	}
	bw.GlobalQuotaGiB = 4
	if exceeded, _, _ = mgr.QuotaStatus(ctx, bw); exceeded {
		t.Fatal("quota under limit must not be exceeded")
	}

	bw = BandwidthConfig{Limits: map[string]DeviceLimit{
		"aa:bb:cc:dd:ee:01": {MAC: "aa:bb:cc:dd:ee:01", Profile: ProfileNormal, DownKbps: 4096, UpKbps: 2048, DailyMiB: 512, MonthlyMiB: 2048},
	}}
	views := LimitsWithUsage(bw, repo.usage)
	if len(views) != 1 {
		t.Fatalf("views = %+v", views)
	}
	if views[0].TodayMiB < 119 || views[0].TodayMiB > 121 || views[0].MonthMiB < 1199 || views[0].MonthMiB > 1201 {
		t.Fatalf("usage view = %+v, want ~120 MiB today and ~1200 MiB this month", views[0])
	}
}

func TestTrafficRateFromCounters(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	clock := base
	counters := &fakeCounters{counters: map[string]domain.Counters{
		"wlan0": {RxBytes: 1000, TxBytes: 200},
	}}
	mon := NewConnectionMonitor(newFakeRepo(), newFakeOS(), counters, nil, func() time.Time { return clock })
	first, err := mon.Traffic(ctx, "wlan0")
	if err != nil {
		t.Fatalf("first traffic: %v", err)
	}
	if first.DownloadBPS != 0 || first.UploadBPS != 0 || first.RxTotal != 1000 || first.TxTotal != 200 {
		t.Fatalf("first sample must seed the rate baseline: %+v", first)
	}
	clock = base.Add(2 * time.Second)
	counters.counters["wlan0"] = domain.Counters{RxBytes: 3000, TxBytes: 800}
	second, err := mon.Traffic(ctx, "wlan0")
	if err != nil {
		t.Fatalf("second traffic: %v", err)
	}
	if second.DownloadBPS != 1000 || second.UploadBPS != 300 {
		t.Fatalf("rates = %v/%v, want 1000/300 B/s", second.DownloadBPS, second.UploadBPS)
	}
	if _, err := mon.Traffic(ctx, "missing"); err == nil {
		t.Fatal("missing interface must fail")
	}
}
