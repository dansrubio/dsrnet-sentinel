// modules/dashboard/loaders.go
// The per-section store queries behind Loader.Load.
// Used by dashboard.go; depends on modules/domain, modules/store, modules/usage and modules/cmdutil.
package dashboard

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

// newestByLabel picks the first (newest) metric carrying each label value
// from a Desc-ordered result. Metrics without the label are skipped.
func newestByLabel(ms []domain.Metric, label string) map[string]domain.Metric {
	out := make(map[string]domain.Metric, len(ms))
	for _, m := range ms {
		if k := m.Labels.Get(label); k != "" {
			if _, seen := out[k]; !seen {
				out[k] = m
			}
		}
	}
	return out
}

// joinGeoLine renders "city, country · ASN · org", skipping empty parts.
func joinGeoLine(labels domain.Labels) string {
	var parts []string
	place := make([]string, 0, 2)
	for _, k := range []string{"city", "country"} {
		v := labels.Get(k)
		if v != "" {
			place = append(place, v)
		}
	}
	if len(place) > 0 {
		parts = append(parts, strings.Join(place, ", "))
	}
	for _, k := range []string{"asn", "org"} {
		v := labels.Get(k)
		if v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " · ")
}

// loadInterfaces reads the newest rx/tx rates per interface.
func loadInterfaces(ctx context.Context, r *store.Reader) ([]IfaceRow, error) {
	rxMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "iface", Metric: "rx_rate", Desc: true, Limit: scanLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("dashboard: rx rates: %w", err)
	}
	txMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "iface", Metric: "tx_rate", Desc: true, Limit: scanLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("dashboard: tx rates: %w", err)
	}
	rxByIface := newestByLabel(rxMS, "iface")
	txByIface := newestByLabel(txMS, "iface")
	names := make(map[string]struct{}, len(rxByIface)+len(txByIface))
	for name := range rxByIface {
		names[name] = struct{}{}
	}
	for name := range txByIface {
		names[name] = struct{}{}
	}
	rows := make([]IfaceRow, 0, len(names))
	for name := range names {
		row := IfaceRow{Iface: name, RxRate: rxByIface[name].Value, TxRate: txByIface[name].Value}
		if rxByIface[name].Timestamp.After(txByIface[name].Timestamp) {
			row.At = rxByIface[name].Timestamp
		} else {
			row.At = txByIface[name].Timestamp
		}
		row.At = row.At.UTC()
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b IfaceRow) int { return cmp.Compare(a.Iface, b.Iface) })
	return rows, nil
}

// addInterfaceInfo completes the rows with the live configuration. A failed
// read leaves Info nil: the stored rates are still worth showing.
func (l *Loader) addInterfaceInfo(ctx context.Context, rows []IfaceRow) {
	if l.ifaces == nil {
		return
	}
	infos, err := l.ifaces(ctx)
	if err != nil {
		return
	}
	byName := make(map[string]domain.InterfaceInfo, len(infos))
	for _, info := range infos {
		byName[info.Name] = info
	}
	for i := range rows {
		if info, ok := byName[rows[i].Iface]; ok {
			rows[i].Info = &info
		}
	}
}

// loadPing reads the newest probe samples per ping target.
func loadPing(ctx context.Context, r *store.Reader) ([]PingRow, error) {
	byMetric := make(map[string]map[string]domain.Metric, 4)
	for _, metric := range []string{"ok", "rtt_ms", "jitter_ms", "loss_percent"} {
		ms, err := r.LatestMetrics(ctx, store.MetricFilter{
			Source: "ping", Metric: metric, Desc: true, Limit: scanLimit,
		})
		if err != nil {
			return nil, fmt.Errorf("dashboard: ping %s: %w", metric, err)
		}
		byMetric[metric] = newestByLabel(ms, "target")
	}
	others := func(metric, target string) float64 { return byMetric[metric][target].Value }
	rows := make([]PingRow, 0, len(byMetric["ok"]))
	for target, ok := range byMetric["ok"] {
		rows = append(rows, PingRow{
			Target:      target,
			OK:          ok.Value > 0.5,
			RTTMS:       others("rtt_ms", target),
			JitterMS:    others("jitter_ms", target),
			LossPercent: others("loss_percent", target),
			At:          ok.Timestamp.UTC(),
		})
	}
	slices.SortFunc(rows, func(a, b PingRow) int { return cmp.Compare(a.Target, b.Target) })
	return rows, nil
}

// loadDevices reads the newest device_present sample per MAC and keeps the
// devices seen as present (>= 0.5).
func loadDevices(ctx context.Context, r *store.Reader) ([]DeviceRow, error) {
	ms, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "lan", Metric: "device_present", Desc: true, Limit: devicesScanLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("dashboard: devices: %w", err)
	}
	rows := make([]DeviceRow, 0)
	for mac, m := range newestByLabel(ms, "mac") {
		if m.Value < 0.5 {
			continue
		}
		rows = append(rows, DeviceRow{
			MAC:      mac,
			IP:       m.Labels.Get("ip"),
			Iface:    m.Labels.Get("iface"),
			Hostname: m.Labels.Get("hostname"),
			Vendor:   m.Labels.Get("vendor"),
			Model:    m.Labels.Get("model"),
			LastSeen: m.Timestamp.UTC(),
		})
	}
	slices.SortFunc(rows, func(a, b DeviceRow) int { return cmp.Compare(a.MAC, b.MAC) })
	return rows, nil
}

// loadUsage reads the day and month totals plus the month projection from a
// single month-to-date scan, so the costly counter series is read only once.
func loadUsage(ctx context.Context, r *store.Reader, now time.Time) (UsageSummary, error) {
	now = now.UTC()
	month, err := usage.RangeQuery(ctx, r, usage.PeriodMonth, "",
		domain.MonthStart(now), now)
	if err != nil {
		return UsageSummary{}, fmt.Errorf("dashboard: month usage: %w", err)
	}
	var dayRx, dayTx uint64
	today := domain.DayStart(now)
	for _, b := range month.Buckets {
		if b.Start.Equal(today) {
			dayRx += b.RxBytes
			dayTx += b.TxBytes
		}
	}
	proj := usage.ProjectTotals(month.TotalRx, month.TotalTx, now)
	return UsageSummary{
		DayRxBytes:   dayRx,
		DayTxBytes:   dayTx,
		MonthRxBytes: month.TotalRx,
		MonthTxBytes: month.TotalTx,
		ProjRxBytes:  proj.ProjRx,
		ProjTxBytes:  proj.ProjTx,
	}, nil
}

// loadTrafficHistory reads the newest rx_rate and tx_rate samples, sums all
// interfaces that share a timestamp and returns the latest points oldest
// first. The store is read in descending order so old samples are dropped.
func loadTrafficHistory(ctx context.Context, r *store.Reader) ([]TrafficPoint, error) {
	rxMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "iface", Metric: "rx_rate", Desc: true, Limit: historyScanLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("dashboard: traffic rx history: %w", err)
	}
	txMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "iface", Metric: "tx_rate", Desc: true, Limit: historyScanLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("dashboard: traffic tx history: %w", err)
	}
	type bucket struct {
		at     time.Time
		rx, tx float64
	}
	byTime := make(map[int64]*bucket, len(rxMS)+len(txMS))
	add := func(ms []domain.Metric, download bool) {
		for _, m := range ms {
			if m.Timestamp.IsZero() {
				continue
			}
			key := m.Timestamp.UnixNano()
			b := byTime[key]
			if b == nil {
				b = &bucket{at: m.Timestamp.UTC()}
				byTime[key] = b
			}
			v := m.Value
			if v < 0 {
				v = 0
			}
			if download {
				b.rx += v
			} else {
				b.tx += v
			}
		}
	}
	add(rxMS, true)
	add(txMS, false)
	out := make([]TrafficPoint, 0, len(byTime))
	for _, b := range byTime {
		out = append(out, TrafficPoint{At: b.at, RxRate: b.rx, TxRate: b.tx})
	}
	slices.SortFunc(out, func(a, b TrafficPoint) int { return a.At.Compare(b.At) })
	if len(out) > trafficPointsLimit {
		out = out[len(out)-trafficPointsLimit:]
	}
	return out, nil
}

// loadLatencyHistory averages the rtt_ms samples of all ping targets that
// share a timestamp and returns the latest points oldest first.
func loadLatencyHistory(ctx context.Context, r *store.Reader) ([]LatencyPoint, error) {
	ms, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "ping", Metric: "rtt_ms", Desc: true, Limit: latencyScanLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("dashboard: latency history: %w", err)
	}
	type bucket struct {
		at    time.Time
		sum   float64
		count int
	}
	byTime := make(map[int64]*bucket, len(ms))
	for _, m := range ms {
		if m.Timestamp.IsZero() {
			continue
		}
		key := m.Timestamp.UnixNano()
		b := byTime[key]
		if b == nil {
			b = &bucket{at: m.Timestamp.UTC()}
			byTime[key] = b
		}
		b.sum += m.Value
		b.count++
	}
	out := make([]LatencyPoint, 0, len(byTime))
	for _, b := range byTime {
		if b.count == 0 {
			continue
		}
		out = append(out, LatencyPoint{At: b.at, RTTMS: b.sum / float64(b.count)})
	}
	slices.SortFunc(out, func(a, b LatencyPoint) int { return a.At.Compare(b.At) })
	if len(out) > latencyPointsLimit {
		out = out[len(out)-latencyPointsLimit:]
	}
	return out, nil
}

// loadEvents reads the counts and the events of the last window, newest first.
func loadEvents(ctx context.Context, r *store.Reader, now time.Time) ([]EventRow, int64, int64, error) {
	open, err := r.CountEvents(ctx, store.EventFilter{OpenOnly: true})
	if err != nil {
		return nil, 0, 0, fmt.Errorf("dashboard: open events: %w", err)
	}
	last24h, err := r.CountEvents(ctx, store.EventFilter{Since: now.Add(-eventsWindow)})
	if err != nil {
		return nil, 0, 0, fmt.Errorf("dashboard: recent events: %w", err)
	}
	recent, err := r.Events(ctx, store.EventFilter{Since: now.Add(-eventsWindow), Limit: eventsLimit})
	if err != nil {
		return nil, 0, 0, fmt.Errorf("dashboard: events: %w", err)
	}
	slices.Reverse(recent) // stored oldest first; the GUI shows newest first
	rows := make([]EventRow, 0, len(recent))
	for _, ev := range recent {
		row := EventRow{
			ID:        ev.ID,
			Type:      ev.Type,
			Severity:  string(ev.Severity),
			StartedAt: ev.StartedAt.UTC(),
			Open:      ev.IsOpen(),
			Duration:  cmdutil.FormatDuration(ev.Duration(now)),
			Labels:    joinLabels(ev.Labels),
		}
		if ev.EndedAt != nil {
			ended := ev.EndedAt.UTC()
			row.EndedAt = &ended
		}
		rows = append(rows, row)
	}
	return rows, open, last24h, nil
}

// joinLabels renders labels as "k=v, k=v" sorted by key, for the events table.
func joinLabels(labels domain.Labels) string {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if labels[k] != "" {
			parts = append(parts, k+"="+labels[k])
		}
	}
	return strings.Join(parts, ", ")
}
