// modules/stats/stats_test.go
// Tests for Compute and the CSV/JSON exporters using a fixture store.
// Used by go test only; depends on modules/stats, modules/store, modules/domain and the standard library.

package stats

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

var testBase = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func openFixture(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "telemetry.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func seedFixture(t *testing.T, s *store.Store) {
	t.Helper()
	w, err := s.Writer()
	if err != nil {
		t.Fatalf("Writer: %v", err)
	}
	at := func(sec int) time.Time { return testBase.Add(time.Duration(sec) * time.Second) }
	m := func(sec int, source, name string, labels domain.Labels, value float64) domain.Metric {
		return domain.Metric{Timestamp: at(sec), Source: source, Metric: name, Labels: labels, Value: value}
	}
	iface := func(name string) domain.Labels { return domain.Labels{"iface": name} }
	target := func(name string) domain.Labels { return domain.Labels{"target": name} }
	host := domain.Labels{"host": "example.com", "resolver": "1.1.1.1"}
	url := domain.Labels{"url": "https://example.com"}

	batch := []domain.Metric{
		m(-10, "iface", "rx_bytes", iface("eth0"), 1000),
		m(10, "iface", "rx_bytes", iface("eth0"), 1300),
		m(50, "iface", "rx_bytes", iface("eth0"), 1800),
		m(70, "iface", "rx_bytes", iface("eth0"), 2000),
		m(80, "iface", "rx_bytes", iface("eth0"), 500),
		m(100, "iface", "rx_bytes", iface("eth0"), 700),
		m(10, "iface", "tx_bytes", iface("eth0"), 100),
		m(50, "iface", "tx_bytes", iface("eth0"), 250),
		m(70, "iface", "tx_bytes", iface("eth0"), 300),
		m(10, "iface", "rx_bytes", iface("wlan0"), 10),
		m(40, "iface", "rx_bytes", iface("wlan0"), 40),
		m(10, "iface", "rx_rate", iface("eth0"), 100),
		m(50, "iface", "rx_rate", iface("eth0"), 300),
		m(70, "iface", "rx_rate", iface("eth0"), 50),
		m(10, "iface", "rx_rate", iface("wlan0"), 10),
		m(50, "iface", "rx_rate", iface("wlan0"), 30),
		m(10, "iface", "tx_rate", iface("eth0"), 20),
		m(50, "iface", "tx_rate", iface("eth0"), 40),
		m(70, "iface", "tx_rate", iface("eth0"), 10),
		m(15, "ping", "ok", target("1.1.1.1"), 1),
		m(45, "ping", "ok", target("1.1.1.1"), 0),
		m(75, "ping", "ok", target("1.1.1.1"), 1),
		m(20, "ping", "ok", target("8.8.8.8"), 1),
		m(15, "ping", "rtt_ms", target("1.1.1.1"), 10),
		m(75, "ping", "rtt_ms", target("1.1.1.1"), 20),
		m(20, "ping", "rtt_ms", target("8.8.8.8"), 30),
		m(15, "ping", "loss_percent", target("1.1.1.1"), 0),
		m(75, "ping", "loss_percent", target("1.1.1.1"), 50),
		m(20, "ping", "loss_percent", target("8.8.8.8"), 0),
		m(15, "dns", "ok", host, 1),
		m(75, "dns", "ok", host, 0),
		m(15, "dns", "duration_ms", host, 5),
		m(15, "http", "ok", url, 1),
		m(15, "http", "duration_ms", url, 40),
	}
	if _, err := w.WriteMetrics(context.Background(), batch); err != nil {
		t.Fatalf("WriteMetrics: %v", err)
	}
	events := []domain.Event{
		{Type: "device_appeared", Severity: domain.SeverityInfo, StartedAt: at(10)},
		{Type: "device_appeared", Severity: domain.SeverityInfo, StartedAt: at(20)},
		{Type: "link_down", Severity: domain.SeverityWarning, StartedAt: at(70)},
		{Type: "link_down", Severity: domain.SeverityWarning, StartedAt: at(-3600)},
	}
	for _, ev := range events {
		if _, err := w.WriteEvent(context.Background(), ev); err != nil {
			t.Fatalf("WriteEvent: %v", err)
		}
	}
}

func closeTo(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestComputeMinute(t *testing.T) {
	s := openFixture(t)
	seedFixture(t, s)
	now := testBase.Add(150 * time.Second)
	snap, err := Compute(context.Background(), s.Reader(), Request{
		Granularity: Minute, From: testBase, To: testBase.Add(3 * time.Minute), Now: now,
	})
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if len(snap.Buckets) != 3 || !snap.From.Equal(testBase) ||
		!snap.To.Equal(testBase.Add(3*time.Minute)) {
		t.Fatalf("window = %s..%s with %d buckets", snap.From, snap.To, len(snap.Buckets))
	}
	if snap.TotalRxBytes != 930 || snap.TotalTxBytes != 200 || snap.TotalEvents != 3 {
		t.Errorf("totals = %d/%d/%d, want 930/200/3", snap.TotalRxBytes, snap.TotalTxBytes, snap.TotalEvents)
	}

	b0, b1, b2 := snap.Buckets[0], snap.Buckets[1], snap.Buckets[2]
	if b0.RxBytes != 530 || b0.TxBytes != 150 || b0.Events != 2 || !b0.Complete {
		t.Errorf("bucket 0 = %+v", b0)
	}
	if !closeTo(b0.RxRateAvg, 110) || b0.RxRateMax != 300 ||
		!closeTo(b0.TxRateAvg, 30) || b0.TxRateMax != 40 {
		t.Errorf("bucket 0 rates = %+v", b0)
	}
	if b0.PingSamples != 3 || b0.PingOK != 2 || !closeTo(b0.PingAvgMS, 20) ||
		b0.PingMaxMS != 30 || b0.PingMaxLoss != 0 {
		t.Errorf("bucket 0 ping = %+v", b0)
	}
	if b0.DNSSamples != 1 || b0.DNSOK != 1 || b0.DNSAvgMS != 5 || b0.DNSMaxMS != 5 {
		t.Errorf("bucket 0 dns = %+v", b0)
	}
	if b0.HTTPSamples != 1 || b0.HTTPOK != 1 || b0.HTTPAvgMS != 40 || b0.HTTPMaxMS != 40 {
		t.Errorf("bucket 0 http = %+v", b0)
	}
	if b1.RxBytes != 400 || b1.TxBytes != 50 || b1.Events != 1 || !b1.Complete {
		t.Errorf("bucket 1 = %+v", b1)
	}
	if b1.PingSamples != 1 || b1.PingOK != 1 || b1.PingAvgMS != 20 ||
		b1.PingMaxMS != 20 || b1.PingMaxLoss != 50 {
		t.Errorf("bucket 1 ping = %+v", b1)
	}
	if b1.DNSSamples != 1 || b1.DNSOK != 0 || b1.DNSAvgMS != 0 {
		t.Errorf("bucket 1 dns = %+v", b1)
	}
	if b2.RxBytes != 0 || b2.TxBytes != 0 || b2.Events != 0 || b2.Complete {
		t.Errorf("bucket 2 = %+v", b2)
	}

	if len(snap.Interfaces) != 2 || snap.Interfaces[0].Name != "eth0" {
		t.Fatalf("interfaces = %+v", snap.Interfaces)
	}
	eth := snap.Interfaces[0]
	if eth.RxBytes != 900 || eth.TxBytes != 200 || eth.RxRateMax != 300 ||
		!closeTo(eth.RxRateAvg, 150) || !closeTo(eth.TxRateAvg, 70.0/3) || eth.TxRateMax != 40 {
		t.Errorf("eth0 = %+v", eth)
	}
	if wlan := snap.Interfaces[1]; wlan.Name != "wlan0" || wlan.RxBytes != 30 || wlan.RxRateAvg != 20 {
		t.Errorf("wlan0 = %+v", wlan)
	}

	if len(snap.Protocols) != 3 {
		t.Fatalf("protocols = %+v", snap.Protocols)
	}
	ping := snap.Protocols[0]
	if ping.Protocol != "ping" || ping.Samples != 4 || ping.OK != 3 ||
		!closeTo(ping.SuccessPercent, 75) || !closeTo(ping.AvgMS, 20) || ping.MaxMS != 30 {
		t.Errorf("ping protocol = %+v", ping)
	}
	if dns := snap.Protocols[1]; dns.Protocol != "dns" || dns.Samples != 2 || dns.OK != 1 ||
		!closeTo(dns.SuccessPercent, 50) || dns.AvgMS != 5 {
		t.Errorf("dns protocol = %+v", dns)
	}
	if http := snap.Protocols[2]; http.Protocol != "http" || http.Samples != 1 || http.OK != 1 ||
		!closeTo(http.SuccessPercent, 100) || http.AvgMS != 40 {
		t.Errorf("http protocol = %+v", http)
	}

	if len(snap.Destinations) != 4 {
		t.Fatalf("destinations = %+v", snap.Destinations)
	}
	d0 := snap.Destinations[0]
	if d0.Protocol != "ping" || d0.Target != "1.1.1.1" || d0.Samples != 3 || d0.OK != 2 ||
		!closeTo(d0.SuccessPercent, 200.0/3) || !closeTo(d0.AvgMS, 15) || d0.MaxMS != 20 ||
		!closeTo(d0.LossAvgPercent, 25) || d0.LossMaxPercent != 50 {
		t.Errorf("destination 0 = %+v", d0)
	}
	if d1 := snap.Destinations[1]; d1.Target != "8.8.8.8" || d1.Samples != 1 || d1.AvgMS != 30 {
		t.Errorf("destination 1 = %+v", d1)
	}
	if d2 := snap.Destinations[2]; d2.Protocol != "dns" || d2.Target != "example.com" ||
		d2.Samples != 2 || d2.OK != 1 || d2.AvgMS != 5 {
		t.Errorf("destination 2 = %+v", d2)
	}
	if d3 := snap.Destinations[3]; d3.Protocol != "http" || d3.Target != "https://example.com" ||
		d3.Samples != 1 || d3.AvgMS != 40 {
		t.Errorf("destination 3 = %+v", d3)
	}

	if len(snap.Events) != 2 || snap.Events[0].Type != "device_appeared" ||
		snap.Events[0].Count != 2 || snap.Events[1].Type != "link_down" {
		t.Errorf("events = %+v", snap.Events)
	}

	p := snap.Peaks
	if p.RxRate == nil || p.RxRate.Value != 300 || p.RxRate.Subject != "eth0" ||
		!p.RxRate.At.Equal(testBase.Add(50*time.Second)) {
		t.Errorf("rx peak = %+v", p.RxRate)
	}
	if p.TxRate == nil || p.TxRate.Value != 40 || p.TxRate.Subject != "eth0" {
		t.Errorf("tx peak = %+v", p.TxRate)
	}
	if p.PingRTT == nil || p.PingRTT.Value != 30 || p.PingRTT.Subject != "8.8.8.8" {
		t.Errorf("rtt peak = %+v", p.PingRTT)
	}
	if p.PingLoss == nil || p.PingLoss.Value != 50 || p.PingLoss.Subject != "1.1.1.1" {
		t.Errorf("loss peak = %+v", p.PingLoss)
	}
	if p.DNSDuration == nil || p.DNSDuration.Value != 5 || p.DNSDuration.Subject != "example.com" {
		t.Errorf("dns peak = %+v", p.DNSDuration)
	}
	if p.HTTPDuration == nil || p.HTTPDuration.Value != 40 || p.HTTPDuration.Subject != "https://example.com" {
		t.Errorf("http peak = %+v", p.HTTPDuration)
	}
	if p.BusiestBucket == nil || p.BusiestBucket.Value != 680 ||
		!p.BusiestBucket.Start.Equal(testBase) {
		t.Errorf("busiest bucket = %+v", p.BusiestBucket)
	}
	if p.MostEvents == nil || p.MostEvents.Value != 2 || !p.MostEvents.Start.Equal(testBase) {
		t.Errorf("most events bucket = %+v", p.MostEvents)
	}
}

func TestComputeHourAndAlignment(t *testing.T) {
	s := openFixture(t)
	seedFixture(t, s)
	ctx := context.Background()

	hour, err := Compute(ctx, s.Reader(), Request{
		Granularity: Hour, From: testBase, To: testBase.Add(2 * time.Hour),
		Now: testBase.Add(3 * time.Hour),
	})
	if err != nil {
		t.Fatalf("Compute hour: %v", err)
	}
	if len(hour.Buckets) != 2 || hour.Buckets[0].RxBytes != 930 ||
		hour.Buckets[0].Events != 3 || hour.Buckets[0].PingSamples != 4 ||
		hour.Buckets[1].RxBytes != 0 || !hour.Buckets[0].Complete {
		t.Errorf("hour buckets = %+v", hour.Buckets)
	}
	if hour.Peaks.BusiestBucket == nil || hour.Peaks.BusiestBucket.Value != 1130 {
		t.Errorf("hour busiest = %+v", hour.Peaks.BusiestBucket)
	}

	dayStart := testBase.Truncate(24 * time.Hour)
	day, err := Compute(ctx, s.Reader(), Request{
		Granularity: Day, From: dayStart, To: dayStart.Add(24 * time.Hour),
		Now: dayStart.Add(48 * time.Hour),
	})
	if err != nil || len(day.Buckets) != 1 || day.Buckets[0].RxBytes != 1230 ||
		day.Buckets[0].Events != 4 {
		t.Errorf("day = %+v, %v", day.Buckets, err)
	}

	aligned, err := Compute(ctx, s.Reader(), Request{
		Granularity: Minute, From: testBase.Add(30 * time.Second),
		To: testBase.Add(130 * time.Second), Now: testBase.Add(10 * time.Minute),
	})
	if err != nil {
		t.Fatalf("Compute aligned: %v", err)
	}
	if len(aligned.Buckets) != 3 || !aligned.From.Equal(testBase) ||
		!aligned.To.Equal(testBase.Add(3*time.Minute)) {
		t.Errorf("aligned window = %s..%s with %d buckets",
			aligned.From, aligned.To, len(aligned.Buckets))
	}
}

func TestComputeEmptyAndValidation(t *testing.T) {
	s := openFixture(t)
	ctx := context.Background()
	empty, err := Compute(ctx, s.Reader(), Request{
		Granularity: Minute, From: testBase, To: testBase.Add(2 * time.Minute),
		Now: testBase.Add(3 * time.Minute),
	})
	if err != nil {
		t.Fatalf("Compute empty: %v", err)
	}
	if len(empty.Buckets) != 2 || empty.Buckets != nil && empty.Buckets[0].RxBytes != 0 {
		t.Errorf("empty buckets = %+v", empty.Buckets)
	}
	if empty.Interfaces == nil || empty.Destinations == nil ||
		empty.Protocols == nil || empty.Events == nil {
		t.Errorf("empty slices must not be nil: %+v", empty)
	}
	if empty.Peaks.RxRate != nil || empty.Peaks.BusiestBucket != nil {
		t.Errorf("empty peaks = %+v", empty.Peaks)
	}
	if !empty.Empty() {
		t.Error("empty snapshot is not Empty")
	}
	seedFixture(t, s)
	full, err := Compute(ctx, s.Reader(), Request{
		Granularity: Minute, From: testBase, To: testBase.Add(2 * time.Minute),
		Now: testBase.Add(3 * time.Minute),
	})
	if err != nil {
		t.Fatalf("Compute full: %v", err)
	}
	if full.Empty() {
		t.Error("seeded snapshot is Empty")
	}

	if _, err := Compute(ctx, nil, Request{Granularity: Minute, From: testBase, To: testBase}); err == nil {
		t.Error("nil reader succeeded")
	}
	if _, err := Compute(ctx, s.Reader(), Request{
		Granularity: "week", From: testBase, To: testBase.Add(time.Hour),
	}); err == nil {
		t.Error("invalid granularity succeeded")
	}
	if _, err := Compute(ctx, s.Reader(), Request{
		Granularity: Minute, To: testBase.Add(time.Hour),
	}); err == nil {
		t.Error("zero From succeeded")
	}
	if _, err := Compute(ctx, s.Reader(), Request{
		Granularity: Minute, From: testBase, To: testBase,
	}); err == nil {
		t.Error("empty range succeeded")
	}
	if _, err := Compute(ctx, s.Reader(), Request{
		Granularity: Minute, From: testBase, To: testBase.Add(1001 * time.Minute),
	}); err == nil {
		t.Error("range over maxBuckets succeeded")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Compute(canceled, s.Reader(), Request{
		Granularity: Minute, From: testBase, To: testBase.Add(time.Minute),
	}); err == nil {
		t.Error("canceled context succeeded")
	}
}

func TestExports(t *testing.T) {
	s := openFixture(t)
	seedFixture(t, s)
	snap, err := Compute(context.Background(), s.Reader(), Request{
		Granularity: Minute, From: testBase, To: testBase.Add(3 * time.Minute),
		Now: testBase.Add(150 * time.Second),
	})
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}

	var csvBuf bytes.Buffer
	if err := WriteCSV(&csvBuf, snap); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(csvBuf.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("csv rows = %d, want 4", len(rows))
	}
	if len(rows[0]) != len(csvHeader) || rows[0][0] != "bucket_start" ||
		rows[0][len(rows[0])-1] != "events" {
		t.Errorf("csv header = %v", rows[0])
	}
	if rows[1][0] != "2026-03-01T12:00:00Z" || rows[1][2] != "true" ||
		rows[1][3] != "530" || rows[1][4] != "150" || rows[1][22] != "2" {
		t.Errorf("csv row 1 = %v", rows[1])
	}
	if rows[2][3] != "400" || rows[2][22] != "1" || rows[3][2] != "false" {
		t.Errorf("csv rows 2-3 = %v / %v", rows[2], rows[3])
	}

	var jsonBuf bytes.Buffer
	if err := WriteJSON(&jsonBuf, snap); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	if !strings.Contains(jsonBuf.String(), `"granularity": "minute"`) ||
		!strings.HasSuffix(jsonBuf.String(), "\n") {
		t.Errorf("json output = %q", jsonBuf.String())
	}
	var decoded Snapshot
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if decoded.TotalRxBytes != snap.TotalRxBytes || len(decoded.Buckets) != 3 ||
		decoded.Peaks.BusiestBucket == nil || decoded.Peaks.BusiestBucket.Value != 680 {
		t.Errorf("decoded = %+v", decoded)
	}
}
