// modules/app/hostpos_stats.go
// HostPOS WiFi statistics tab: six real-data charts, range/custom filters and request capture.
// Used by hostpos.go; depends on hotspot, gtkui and the HostPOS UI helpers.
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

// hpStatsUI holds the widgets of the statistics tab.
type hpStatsUI struct {
	rangeDrop    *gtkui.DropDown
	rangeVals    []string
	rangeLabels  []string
	metricDrop   *gtkui.DropDown
	metricVals   []string
	from         *gtkui.Entry
	to           *gtkui.Entry
	custom       hotspot.TimeRange
	note         *gtkui.Label
	trafficChart *gtkui.Chart
	connChart    *gtkui.Chart
	speedChart   *gtkui.Chart
	barsBox      *gtkui.Box
	barsEmpty    *gtkui.Label
	donut        *gtkui.DonutChart
	donutLegend  *gtkui.Box
	donutEmpty   *gtkui.Label
	availSummary *gtkui.Label
	availBox     *gtkui.Box
	availEmpty   *gtkui.Label
}

// hpRequest is a thread-safe copy of the UI filters captured on the GTK thread.
type hpRequest struct {
	active     string
	dashRange  hotspot.TimeRange
	dashMetric string
	statRange  hotspot.TimeRange
	statMetric string
	realtime   hotspot.TimeRange
	evFilter   hotspot.EventFilter
}

// dashWindow converts the dashboard interval selector into a real time range.
func (hp *hostposPage) dashWindow(now time.Time) hotspot.TimeRange {
	name := "5m"
	if hp.dash.rangeDrop != nil {
		if i := hp.dash.rangeDrop.Selected(); i >= 0 && i < len(dashRanges) {
			name = dashRanges[i]
		}
	}
	var d time.Duration
	switch name {
	case "60s":
		d = 60 * time.Second
	case "5m":
		d = 5 * time.Minute
	case "15m":
		d = 15 * time.Minute
	default:
		d = time.Hour
	}
	return hotspot.TimeRange{From: now.Add(-d), To: now}
}

func (hp *hostposPage) statWindow(now time.Time) hotspot.TimeRange {
	name := "24h"
	if hp.st.rangeDrop != nil {
		if i := hp.st.rangeDrop.Selected(); i >= 0 && i < len(hp.st.rangeVals) {
			name = hp.st.rangeVals[i]
		}
	}
	if name == "custom" {
		if !hp.st.custom.From.IsZero() && !hp.st.custom.To.IsZero() {
			return hp.st.custom
		}
		return hotspot.ParseRangeDuration("24h", now)
	}
	return hotspot.ParseRangeDuration(name, now)
}

func (hp *hostposPage) statMetric() string {
	if hp.st.metricDrop != nil {
		switch hp.st.metricDrop.Selected() {
		case 1:
			return "upload"
		}
	}
	_ = hp
	return "download"
}

// captureRequest reads all GTK widgets on the main thread before the worker starts.
func (hp *hostposPage) captureRequest() hpRequest {
	now := time.Now()
	req := hpRequest{active: hp.active}
	if hp.dash.metricDrop != nil && hp.dash.metricDrop.Selected() == 1 {
		req.dashMetric = "upload"
	} else if hp.dash.metricDrop != nil && hp.dash.metricDrop.Selected() == 2 {
		req.dashMetric = "total"
	} else {
		req.dashMetric = "download"
	}
	req.dashRange = hp.dashWindow(now)
	req.realtime = hotspot.TimeRange{From: now.Add(-60 * time.Second), To: now}
	req.statRange = hp.statWindow(now)
	req.statMetric = hp.statMetric()
	// Events filter.
	q := ""
	if hp.ev.search != nil {
		q = hp.ev.search.GetText()
	}
	req.evFilter = hotspot.EventFilter{Query: q, Limit: 300}
	if hp.ev.typeDrop != nil {
		if i := hp.ev.typeDrop.Selected(); i > 0 && i-1 < len(hp.ev.typeVals) {
			req.evFilter.Types = []string{hp.ev.typeVals[i-1]}
		}
	}
	if hp.ev.rangeDrop != nil {
		idx := hp.ev.rangeDrop.Selected()
		switch {
		case idx == 0:
			req.evFilter.From = now.Add(-time.Hour)
			req.evFilter.To = now
		case idx == 1:
			req.evFilter.From = now.Add(-24 * time.Hour)
			req.evFilter.To = now
		case idx == 2:
			req.evFilter.From = now.Add(-7 * 24 * time.Hour)
			req.evFilter.To = now
		case idx == 3:
			req.evFilter.From = now.Add(-30 * 24 * time.Hour)
			req.evFilter.To = now
		}
	}
	return req
}

// collectRequested queries only the historical data needed by the active HostPOS page.
func (hp *hostposPage) collectRequested(ctx context.Context, req hpRequest, v *hostposView) error {
	if hp.svc == nil {
		return nil
	}
	stats := hp.svc.Statistics
	switch req.active {
	case "hostpos-dashboard":
		series, err := stats.TrafficSeries(ctx, req.dashRange, 180)
		if err != nil {
			return err
		}
		v.traffic = series
		v.connections = hotspot.ConnectionSeries{Timestamps: series.Timestamps, Connected: series.Connected, MaxRange: maxInts(series.Connected)}
		cons, err := stats.DeviceConsumption(ctx, req.dashRange, req.dashMetric)
		if err != nil {
			return err
		}
		v.consumption = cons
	case "hostpos-traffic":
		series, err := stats.TrafficSeries(ctx, req.statRange, 180)
		if err != nil {
			return err
		}
		v.traffic = series
		rt, err := stats.TrafficSeries(ctx, req.realtime, 60)
		if err != nil {
			return err
		}
		if len(rt.Timestamps) > 0 {
			v.realtime = rt
		} else {
			v.realtime = series
		}
		conns, err := stats.Connections(ctx, req.statRange, 120)
		if err != nil {
			return err
		}
		v.connections = conns
		cons, err := stats.DeviceConsumption(ctx, req.statRange, req.statMetric)
		if err != nil {
			return err
		}
		v.consumption = cons
		avail, err := stats.Availability(ctx, req.statRange)
		if err != nil {
			return err
		}
		v.availability = avail
	case "hostpos-registry":
		evs, err := hp.svc.Events.List(ctx, req.evFilter)
		if err != nil {
			return err
		}
		v.events = evs
	}
	return nil
}

func maxInts(vals []int) int {
	m := 0
	for _, v := range vals {
		if v > m {
			m = v
		}
	}
	return m
}

func (hp *hostposPage) statRangeLabel() string {
	if hp.st.rangeDrop == nil {
		return "24h"
	}
	i := hp.st.rangeDrop.Selected()
	if i >= 0 && i < len(hp.st.rangeLabels) {
		return hp.st.rangeLabels[i]
	}
	return "24h"
}

// buildStatsTab creates the range controls and the six required charts.
func (hp *hostposPage) buildStatsTab() *gtkui.Box {
	page := sectionBox()
	s := &hp.st
	controls := titledCard(hp.a.htr("Filtros temporales y métricas", "Time filters and metrics"))
	filterRow := gtkui.NewBox(false, 10)
	s.rangeVals = []string{"1h", "24h", "7d", "30d", "custom"}
	s.rangeLabels = []string{hp.a.htr("Última hora", "Last hour"), hp.a.htr("Últimas 24 horas", "Last 24 hours"),
		hp.a.htr("Últimos 7 días", "Last 7 days"), hp.a.htr("Últimos 30 días", "Last 30 days"), hp.a.htr("Rango personalizado", "Custom range")}
	s.rangeDrop = gtkui.NewDropDown(s.rangeLabels)
	s.rangeDrop.SetSelected(1)
	s.rangeDrop.ConnectSelected(func() { hp.reloadSoon() })
	filterRow.Append(newLabel(hp.a.htr("Periodo", "Period"), "input-label"))
	filterRow.Append(s.rangeDrop)
	s.metricVals = []string{"download", "upload", "total"}
	s.metricDrop = gtkui.NewDropDown([]string{hp.a.htr("Descarga", "Download"), hp.a.htr("Subida", "Upload"), hp.a.htr("Consumo total", "Total usage")})
	s.metricDrop.ConnectSelected(func() { hp.reloadSoon() })
	filterRow.Append(newLabel(hp.a.htr("Métrica de consumo", "Usage metric"), "input-label"))
	filterRow.Append(s.metricDrop)
	controls.Append(filterRow)
	customRow := gtkui.NewBox(false, 8)
	s.from = gtkui.NewEntry("")
	s.from.SetPlaceholder(hp.a.htr("Desde: 2026-01-02 15:04", "From: 2026-01-02 15:04"))
	s.to = gtkui.NewEntry("")
	s.to.SetPlaceholder(hp.a.htr("Hasta: 2026-01-02 16:04", "To: 2026-01-02 16:04"))
	applyCustom := gtkui.NewButtonWithLabel(hp.a.htr("Aplicar rango personalizado", "Apply custom range"))
	applyCustom.ConnectClicked(func() {
		r, err := hotspot.ParseCustomRange(s.from.GetText(), s.to.GetText(), time.Now())
		if err != nil {
			hp.setNotice(hp.a.htr("Rango personalizado no válido: %v", "Invalid custom range: %v", err), "bad")
			return
		}
		s.custom = r
		s.rangeDrop.SetSelected(4)
		hp.setNotice(hp.a.htr("Rango personalizado aplicado.", "Custom range applied."), "ok")
		hp.reloadSoon()
	})
	customRow.Append(s.from)
	customRow.Append(s.to)
	customRow.Append(applyCustom)
	controls.Append(customRow)
	s.note = newWrapLabel("", "dim")
	controls.Append(s.note)
	page.Append(controls)

	// Chart 1: realtime traffic.
	t1 := titledCard(hp.a.htr("1 · Tráfico en tiempo real (últimos 60 segundos)", "1 · Real-time traffic (last 60 seconds)"))
	s.trafficChart = hp.a.newChart("hostpos-realtime", 180)
	s.trafficChart.SetValueFormat(hp.formatRate, "Download", "Upload")
	t1.Append(s.trafficChart)
	page.Append(t1)

	// Chart 2: consumption per device (horizontal bars).
	t2 := titledCard(hp.a.htr("2 · Consumo por dispositivo", "2 · Usage by device"))
	s.barsEmpty = newWrapLabel("", "dim")
	s.barsBox = gtkui.NewBox(true, 8)
	t2.Append(s.barsEmpty)
	t2.Append(s.barsBox)
	page.Append(t2)

	// Chart 3: consumption distribution (donut).
	t3 := titledCard(hp.a.htr("3 · Distribución del consumo por dispositivo", "3 · Usage distribution by device"))
	donutRow := gtkui.NewBox(false, 20)
	s.donut = gtkui.NewDonutChart(200)
	s.donut.SetColors(donutPalette(hp.a.theme), hp.a.theme.Colors["text"], hp.a.theme.Colors["border"])
	s.donut.SetSlices(nil, hp.a.htr("Sin datos", "No data"))
	donutRow.Append(s.donut)
	s.donutLegend = gtkui.NewBox(true, 6)
	donutRow.Append(s.donutLegend)
	t3.Append(donutRow)
	s.donutEmpty = newWrapLabel("", "dim")
	t3.Append(s.donutEmpty)
	page.Append(t3)

	// Chart 4: connected devices over time.
	t4 := titledCard(hp.a.htr("4 · Conexiones a lo largo del tiempo", "4 · Connections over time"))
	s.connChart = hp.a.newChart("hostpos-connections", 150)
	s.connChart.SetValueFormat(func(v float64) string { return fmt.Sprintf("%.0f", v) }, "Connected", "")
	t4.Append(s.connChart)
	page.Append(t4)

	// Chart 5: speed history.
	t5 := titledCard(hp.a.htr("5 · Historial de velocidad", "5 · Speed history"))
	s.speedChart = hp.a.newChart("hostpos-speed", 160)
	s.speedChart.SetValueFormat(hp.formatRate, "Download", "Upload")
	t5.Append(s.speedChart)
	page.Append(t5)

	// Chart 6: hotspot availability.
	t6 := titledCard(hp.a.htr("6 · Disponibilidad del Hotspot", "6 · Hotspot availability"))
	s.availSummary = newWrapLabel("", "dim")
	t6.Append(s.availSummary)
	s.availEmpty = newWrapLabel("", "dim")
	s.availBox = gtkui.NewBox(true, 6)
	t6.Append(s.availEmpty)
	t6.Append(s.availBox)
	page.Append(t6)
	return page
}

func timeLabels(ts []time.Time, long bool) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		if long {
			out[i] = t.Format("02/01 15:04")
		} else {
			out[i] = t.Format("15:04:05")
		}
	}
	return out
}

func peak2(a, b []float64) float64 {
	var p float64
	for _, v := range a {
		if v > p {
			p = v
		}
	}
	for _, v := range b {
		if v > p {
			p = v
		}
	}
	return p
}

// applyStats renders all statistics widgets from the latest view.
func (hp *hostposPage) applyStats() {
	if hp.active != "hostpos-traffic" {
		return
	}
	s := &hp.st
	if s.trafficChart == nil {
		return
	}
	rangeText := hp.statRangeLabel()
	note := hp.a.htr("Periodo seleccionado: %s · Consumo por dispositivo: %s · Las series se construyen solo con muestras reales recopiladas por HostPOS WiFi.",
		"Selected period: %s · Per-device usage: %s · Series are built only from real samples collected by HostPOS WiFi.",
		rangeText, s.metricVals[maxIdx(s.metricDrop, len(s.metricVals))])
	if hp.view.err != "" {
		note += "\n" + hp.a.htr("Aviso: ", "Warning: ") + hp.view.err
	}
	s.note.SetText(note)
	// Chart 1.
	rt := hp.view.realtime
	if len(rt.Timestamps) == 0 {
		rt = hp.view.traffic
	}
	hp.setRateChart(s.trafficChart, rt, 3600*time.Second)
	hp.setRateChart(s.speedChart, hp.view.traffic, 24*time.Hour)
	// Chart 4.
	conns := hp.view.connections.Connected
	if conns == nil {
		conns = hp.view.traffic.Connected
	}
	cf := make([]float64, len(conns))
	for i, n := range conns {
		cf[i] = float64(n)
	}
	s.connChart.SetLabels(timeLabels(hp.view.traffic.Timestamps, true))
	s.connChart.SetSeries(cf, nil, chartAxisMax(float64(maxInts(conns))))
	s.connChart.SetValueFormat(func(v float64) string { return fmt.Sprintf("%.0f", v) },
		hp.a.htr("Conectados", "Connected"), "")
	// Chart 2 and 3.
	hp.renderStatsBars()
	hp.renderDonut()
	hp.renderAvailability()
}

func maxIdx(d *gtkui.DropDown, n int) int {
	if d == nil {
		return 0
	}
	i := d.Selected()
	if i < 0 || i >= n {
		return 0
	}
	return i
}

func (hp *hostposPage) setRateChart(chart *gtkui.Chart, series hotspot.TrafficSeries, long time.Duration) {
	longFmt := long > 6*time.Hour
	chart.SetLabels(timeLabels(series.Timestamps, longFmt))
	chart.SetSeries(series.Download, series.Upload, chartAxisMax(peak2(series.Download, series.Upload)))
	chart.SetValueFormat(hp.formatRate, "Download", "Upload")
}

// renderStatsBars draws the horizontal per-device bars.
func (hp *hostposPage) renderStatsBars() {
	s := &hp.st
	for _, child := range s.barsBox.Children() {
		s.barsBox.Remove(child)
	}
	if len(hp.view.consumption) == 0 {
		s.barsEmpty.SetText(hp.a.htr("Aún no hay consumo por dispositivo en este periodo. Los datos se recopilan desde que el Hotspot está activo.",
			"No per-device usage in this period yet. Data is collected while the hotspot is running."))
		s.barsEmpty.SetVisible(true)
		return
	}
	s.barsEmpty.SetVisible(false)
	var peak uint64
	for _, c := range hp.view.consumption {
		if c.Total > peak {
			peak = c.Total
		}
	}
	if peak == 0 {
		s.barsEmpty.SetText(hp.a.htr("Los dispositivos detectados aún no han transferido datos en este periodo.",
			"Detected devices have not transferred data in this period yet."))
		s.barsEmpty.SetVisible(true)
		return
	}
	limit := len(hp.view.consumption)
	if limit > 10 {
		limit = 10
	}
	for _, c := range hp.view.consumption[:limit] {
		row := gtkui.NewBox(false, 10)
		name := c.Name
		if c.Label != "" {
			name = c.Label + " · " + name
		}
		lbl := newLabel(fmt.Sprintf("%s (%s)", trimPreview(name, 28), c.MAC), "row-title")
		lbl.SetSizeRequest(290, -1)
		bar := gtkui.NewProgressBar()
		bar.SetShowText(false)
		bar.SetFraction(float64(c.Total) / float64(peak))
		bar.SetHExpand(true)
		val := newLabel(fmt.Sprintf("%s · %s", hp.formatBytes(c.Total), hp.a.htr("bajada", "down")+" "+hp.formatBytes(c.Download)+" · "+hp.a.htr("subida", "up")+" "+hp.formatBytes(c.Upload)), "dim")
		val.SetSizeRequest(230, -1)
		row.Append(lbl)
		row.Append(bar)
		row.Append(val)
		s.barsBox.Append(row)
	}
}

// renderDonut draws the consumption distribution ring and legend.
func (hp *hostposPage) renderDonut() {
	s := &hp.st
	for _, child := range s.donutLegend.Children() {
		s.donutLegend.Remove(child)
	}
	var values []float64
	var labels []string
	var total uint64
	for _, c := range hp.view.consumption {
		if c.Total == 0 {
			continue
		}
		values = append(values, float64(c.Total))
		name := c.Name
		if c.Label != "" {
			name = c.Label + " · " + name
		}
		labels = append(labels, fmt.Sprintf("%s (%s)", name, c.MAC))
		total += c.Total
	}
	colors := donutPalette(hp.a.theme)
	s.donut.SetColors(colors, hp.a.theme.Colors["text"], hp.a.theme.Colors["border"])
	if len(values) == 0 || total == 0 {
		s.donut.SetSlices(nil, hp.a.htr("Sin datos", "No data"))
		s.donut.SetHoverLabels(nil)
		s.donutEmpty.SetText(hp.a.htr("Sin consumo que distribuir en este periodo.", "No usage to distribute in this period."))
		s.donutEmpty.SetVisible(true)
		return
	}
	s.donutEmpty.SetVisible(false)
	s.donut.SetSlices(values, hp.formatBytes(total))
	s.donut.SetHoverLabels(labels)
	for i, c := range hp.view.consumption {
		if c.Total == 0 {
			continue
		}
		row := gtkui.NewBox(false, 8)
		dot := gtkui.NewColorDot(colors[i%len(colors)], 10)
		row.Append(dot)
		name := c.Name
		if c.Label != "" {
			name = c.Label + " · " + name
		}
		pct := 100 * float64(c.Total) / float64(total)
		row.Append(newLabel(fmt.Sprintf("%s (%s) · %.1f%% · %s", name, c.MAC, pct, hp.formatBytes(c.Total)), "dim"))
		s.donutLegend.Append(row)
		if i >= 14 {
			break
		}
	}
}

// renderAvailability lists active/inactive periods derived from persisted events.
func (hp *hostposPage) renderAvailability() {
	s := &hp.st
	for _, child := range s.availBox.Children() {
		s.availBox.Remove(child)
	}
	a := hp.view.availability
	s.availSummary.SetText(hp.a.htr("Tiempo activo: %s · Inactivo: %s · Reinicios: %d · Interrupciones: %d",
		"Active time: %s · Inactive: %s · Restarts: %d · Interruptions: %d",
		hp.formatDuration(a.ActiveSeconds), hp.formatDuration(a.InactiveSeconds), a.Restarts, a.Interruptions))
	if len(a.Segments) == 0 {
		s.availEmpty.SetText(hp.a.htr("Todavía no hay eventos de disponibilidad en este periodo. Se registran al iniciar, detener o reiniciar el Hotspot.",
			"No availability events in this period yet. They are recorded when the hotspot starts, stops or restarts."))
		s.availEmpty.SetVisible(true)
		return
	}
	s.availEmpty.SetVisible(false)
	start := len(a.Segments) - 30
	if start < 0 {
		start = 0
	}
	for _, seg := range a.Segments[start:] {
		row := gtkui.NewBox(false, 8)
		state := hp.a.htr("Inactivo", "Inactive")
		cls := "bad"
		if seg.Running {
			state = hp.a.htr("Activo", "Active")
			cls = "ok"
		}
		dur := seg.End.Sub(seg.Start)
		if dur < 0 {
			dur = 0
		}
		row.Append(newLabel(seg.Start.Format("02/01 15:04:05")+" – "+seg.End.Format("15:04:05"), "dim"))
		row.Append(newLabel(state, cls))
		row.Append(newLabel(hp.formatDuration(int64(dur.Seconds())), "dim"))
		s.availBox.Append(row)
	}
}
