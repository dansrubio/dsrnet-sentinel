// modules/tui/data.go
// Read-only loaders that turn store snapshots into the tab data structs.
// Depends on modules/cmdutil, modules/domain, modules/store and modules/usage;
// every function reports failures through the Err field of its result.
package tui

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
	"github.com/dansrubio/dsrnet-sentinel/modules/usage"
)

// newestByLabel picks the first (newest) metric carrying each label value
// from a Desc-ordered result.
func newestByLabel(ms []domain.Metric, label string) map[string]domain.Metric {
	out := make(map[string]domain.Metric, len(ms))
	for _, m := range ms {
		k := m.Labels.Get(label)
		if _, seen := out[k]; !seen {
			out[k] = m
		}
	}
	return out
}

// loadSummary reads the last metric time, interface and event counts, and
// the optional geo line for the Summary tab.
func loadSummary(ctx context.Context, r *store.Reader, now time.Time, staleAfter time.Duration) summaryData {
	d := summaryData{StaleAfter: staleAfter}

	last, err := r.LatestMetrics(ctx, store.MetricFilter{Desc: true, Limit: 1})
	if err != nil {
		d.Err = err
		return d
	}
	if len(last) == 0 {
		d.Stale = true
	} else {
		d.LastMetricAt = last[0].Timestamp
		d.Stale = now.Sub(last[0].Timestamp) > staleAfter
	}

	ifaceMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "iface", Metric: "rx_rate", Desc: true, Limit: 200,
	})
	if err != nil {
		d.Err = err
		return d
	}
	d.IfaceCount = len(newestByLabel(ifaceMS, "iface"))

	if d.Events24h, err = r.CountEvents(ctx, store.EventFilter{Since: now.Add(-24 * time.Hour)}); err != nil {
		d.Err = err
		return d
	}
	if d.EventsOpen, err = r.CountEvents(ctx, store.EventFilter{OpenOnly: true}); err != nil {
		d.Err = err
		return d
	}

	geoMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "geo", Metric: "geo_info", Desc: true, Limit: 1,
	})
	if err != nil {
		d.Err = err
		return d
	}
	if len(geoMS) > 0 {
		d.GeoLine = joinGeoLine(geoMS[0].Labels)
	}
	return d
}

// joinGeoLine renders "city, country · ASN · org", skipping empty parts.
func joinGeoLine(labels domain.Labels) string {
	var parts []string
	place := make([]string, 0, 2)
	for _, k := range []string{"city", "country"} {
		if v := labels.Get(k); v != "" {
			place = append(place, v)
		}
	}
	if len(place) > 0 {
		parts = append(parts, strings.Join(place, ", "))
	}
	for _, k := range []string{"asn", "org"} {
		if v := labels.Get(k); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " · ")
}

// loadNetwork reads the newest rx/tx rates per interface.
func loadNetwork(ctx context.Context, r *store.Reader, now time.Time) networkData {
	rxMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "iface", Metric: "rx_rate", Desc: true, Limit: 200,
	})
	if err != nil {
		return networkData{Err: err}
	}
	if len(rxMS) == 0 {
		return networkData{}
	}
	txMS, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "iface", Metric: "tx_rate", Desc: true, Limit: 200,
	})
	if err != nil {
		return networkData{Err: err}
	}

	rxByIface := newestByLabel(rxMS, "iface")
	txByIface := newestByLabel(txMS, "iface")
	rows := make([]networkRow, 0, len(rxByIface))
	for iface, rx := range rxByIface {
		row := networkRow{Iface: iface, RxRate: rx.Value, At: rx.Timestamp}
		if tx, ok := txByIface[iface]; ok {
			row.TxRate = tx.Value
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b networkRow) int { return cmp.Compare(a.Iface, b.Iface) })
	return networkData{Rows: rows}
}

// loadDiagnostics reads the newest probe samples per ping target.
func loadDiagnostics(ctx context.Context, r *store.Reader, now time.Time) diagnosticsData {
	filter := func(metric string) store.MetricFilter {
		return store.MetricFilter{Source: "ping", Metric: metric, Desc: true, Limit: 200}
	}
	okMS, err := r.LatestMetrics(ctx, filter("ok"))
	if err != nil {
		return diagnosticsData{Err: err}
	}
	if len(okMS) == 0 {
		return diagnosticsData{}
	}
	var others map[string]map[string]domain.Metric
	others = make(map[string]map[string]domain.Metric, 3)
	for _, metric := range []string{"rtt_ms", "jitter_ms", "loss_percent"} {
		ms, err := r.LatestMetrics(ctx, filter(metric))
		if err != nil {
			return diagnosticsData{Err: err}
		}
		others[metric] = newestByLabel(ms, "target")
	}

	okByTarget := newestByLabel(okMS, "target")
	rows := make([]diagRow, 0, len(okByTarget))
	for target, ok := range okByTarget {
		row := diagRow{
			Target: target,
			OK:     ok.Value > 0.5,
			At:     ok.Timestamp,
		}
		if m, found := others["rtt_ms"][target]; found {
			row.RTTMs = m.Value
		}
		if m, found := others["jitter_ms"][target]; found {
			row.JitterMs = m.Value
		}
		if m, found := others["loss_percent"][target]; found {
			row.LossPct = m.Value
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b diagRow) int { return cmp.Compare(a.Target, b.Target) })
	return diagnosticsData{Rows: rows}
}

// loadDevices reads the newest device_present sample per MAC and keeps the
// devices seen as present (>= 0.5).
func loadDevices(ctx context.Context, r *store.Reader, now time.Time) devicesData {
	ms, err := r.LatestMetrics(ctx, store.MetricFilter{
		Source: "lan", Metric: "device_present", Desc: true, Limit: 5000,
	})
	if err != nil {
		return devicesData{Err: err}
	}
	byMAC := newestByLabel(ms, "mac")
	rows := make([]deviceRow, 0, len(byMAC))
	for mac, m := range byMAC {
		if m.Value < 0.5 {
			continue
		}
		rows = append(rows, deviceRow{
			MAC:      mac,
			IP:       m.Labels.Get("ip"),
			Iface:    m.Labels.Get("iface"),
			Hostname: m.Labels.Get("hostname"),
			Vendor:   m.Labels.Get("vendor"),
			LastSeen: m.Timestamp,
		})
	}
	slices.SortFunc(rows, func(a, b deviceRow) int { return cmp.Compare(a.MAC, b.MAC) })
	return devicesData{Rows: rows}
}

// loadUsage reads the day and month totals plus the month projection.
func loadUsage(ctx context.Context, r *store.Reader, now time.Time) usageData {
	var d usageData
	var err error
	if d.Day, err = usage.Query(ctx, r, usage.PeriodDay, "", now); err != nil {
		d.Err = err
		return d
	}
	if d.Month, err = usage.Query(ctx, r, usage.PeriodMonth, "", now); err != nil {
		d.Err = err
		return d
	}
	if d.Projection, err = usage.ProjectMonth(ctx, r, "", now); err != nil {
		d.Err = err
		return d
	}
	return d
}

// loadAlerts reads the open events and those started within the window
// (newest first), with durations preformatted.
func loadAlerts(ctx context.Context, r *store.Reader, now time.Time, window time.Duration) alertsData {
	var d alertsData
	open, err := r.Events(ctx, store.EventFilter{OpenOnly: true, Limit: 200})
	if err != nil {
		d.Err = err
		return d
	}
	recent, err := r.Events(ctx, store.EventFilter{Since: now.Add(-window), Limit: 200})
	if err != nil {
		d.Err = err
		return d
	}
	d.Open = toAlertRows(open, now)
	slices.Reverse(recent)
	d.Recent = toAlertRows(recent, now)
	return d
}

// toAlertRows flattens events for display, copying the ended-at pointer.
func toAlertRows(events []domain.Event, now time.Time) []alertRow {
	if len(events) == 0 {
		return nil
	}
	rows := make([]alertRow, 0, len(events))
	for _, ev := range events {
		row := alertRow{
			ID:        ev.ID,
			Type:      ev.Type,
			Severity:  ev.Severity,
			StartedAt: ev.StartedAt,
			Duration:  cmdutil.FormatDuration(ev.Duration(now)),
			Labels:    ev.Labels,
		}
		if ev.EndedAt != nil {
			ended := *ev.EndedAt
			row.EndedAt = &ended
		}
		rows = append(rows, row)
	}
	return rows
}
