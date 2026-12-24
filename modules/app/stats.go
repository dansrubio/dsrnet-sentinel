// modules/app/stats.go
// Statistics page: historical buckets, breakdowns, peaks, limits and CSV/JSON export.
// Used by window.go; depends on sections.go helpers, text.go, gtkui, modules/stats and the standard library.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/stats"
)

const (
	statsAutoReload         = 15 * time.Second
	statsLoadTimeout        = 2 * time.Minute
	statsDefaultPreset      = 1
	maxStatsBucketRows      = 60
	maxStatsDestinationRows = 30
	maxStatsEventRows       = 20
)

// statsPreset is one range option of the history selector.
type statsPreset struct {
	granularity stats.Granularity
	span        time.Duration
	labelKey    string
}

// statsPresets are the ranges offered by the segmented selector.
var statsPresets = []statsPreset{
	{stats.Minute, time.Hour, "stats.range1h"},
	{stats.Hour, 24 * time.Hour, "stats.range24h"},
	{stats.Day, 7 * 24 * time.Hour, "stats.range7d"},
	{stats.Day, 30 * 24 * time.Hour, "stats.range30d"},
}

// statsWindow returns the UTC-aligned window of a preset ending after the
// current, possibly incomplete, bucket.
func statsWindow(p statsPreset, now time.Time) (time.Time, time.Time) {
	size := p.granularity.Duration()
	end := domain.Bucket(now.UTC(), size).Add(size)
	return end.Add(-p.span), end
}

// statsRequest builds the Compute request of a preset at now.
func statsRequest(p statsPreset, now time.Time) stats.Request {
	from, to := statsWindow(p, now)
	return stats.Request{Granularity: p.granularity, From: from, To: to, Now: now.UTC()}
}

// statsRowW is one reusable title/detail row inside a statistics card.
type statsRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
}

func newStatsRow() statsRowW {
	root := card()
	row := statsRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "")}
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

// statsRowData is the text of one row before it is rendered.
type statsRowData struct {
	title, detail string
}

// renderStatsRows fills rows with items, creating widgets on demand and
// hiding the leftovers, and returns the updated row slice.
func renderStatsRows(box *gtkui.Box, rows []statsRowW, items []statsRowData) []statsRowW {
	for i, item := range items {
		for i >= len(rows) {
			row := newStatsRow()
			rows = append(rows, row)
			box.Append(row.root)
		}
		rows[i].root.SetVisible(true)
		rows[i].title.SetText(item.title)
		rows[i].detail.SetText(item.detail)
	}
	for _, row := range rows[len(items):] {
		row.root.SetVisible(false)
	}
	return rows
}

// statsList creates a titled card with an optional summary, a row box and an
// empty-state label, and returns them.
func (a *app) statsList(box *gtkui.Box, titleKey, emptyKey string,
	withSummary bool) (*gtkui.Label, *gtkui.Box, *gtkui.Label) {
	c := titledCard(a.tr(titleKey))
	var summary *gtkui.Label
	if withSummary {
		summary = newWrapLabel("", "dim")
		c.Append(summary)
	}
	rows := gtkui.NewBox(true, 6)
	c.Append(rows)
	empty := newWrapLabel(a.tr(emptyKey), "dim")
	c.Append(empty)
	box.Append(c)
	return summary, rows, empty
}

// buildStats creates the Statistics page with summary cards, the history
// chart, breakdowns, peaks, limits and export controls.
func (a *app) buildStats() *gtkui.Box {
	box := a.page("statistics")
	summaryRow := cardRow()
	block := func(key string) *gtkui.Label {
		c := titledCard(a.tr(key))
		c.AddCSSClass("stat-card")
		c.SetHExpand(true)
		value := newWrapLabel("", "")
		c.Append(value)
		summaryRow.Append(c)
		return value
	}
	a.stUsage = block("stats.usage")
	a.stEvents = block("stats.events")
	a.stPing = block("stats.ping")
	box.Append(summaryRow)

	history := titledCard(a.tr("stats.history"))
	history.AddCSSClass("chart-card")
	history.Append(newWrapLabel(a.tr("stats.historySub"), "dim"))
	history.Append(newWrapLabel(a.tr("chart.hint"), "dim"))
	labels := make([]string, len(statsPresets))
	for i, p := range statsPresets {
		labels[i] = a.tr(p.labelKey)
	}
	controls := gtkui.NewBox(false, 8)
	presets, _ := segmented(labels, a.statsPreset, func(i int) {
		a.statsPreset = i
		a.statsSnap = nil
		a.statsLoadedAt = time.Time{}
		if a.st == nil {
			a.clearStatsView("stats.noHistory")
			return
		}
		a.clearStatsView("stats.loading")
		a.loadStats(time.Now())
	})
	controls.Append(presets)
	a.statsReloadBtn = gtkui.NewButtonWithLabel(a.tr("stats.reload"))
	a.statsReloadBtn.ConnectClicked(func() { a.loadStats(time.Now()) })
	controls.Append(a.statsReloadBtn)
	history.Append(controls)
	a.statsStatus = newWrapLabel("", "dim")
	history.Append(a.statsStatus)
	a.statsChart = a.newChart("stats", 200)
	a.statsChart.SetValueFormat(func(v float64) string {
		return dashboard.FormatBytes(uint64(v))
	}, "↓ "+a.tr("chart.legendRx"), "↑ "+a.tr("chart.legendTx"))
	a.statsChart.SetVisible(false)
	history.Append(a.statsChart)
	a.statsChartEmpty = newWrapLabel(a.tr("stats.loading"), "dim")
	history.Append(a.statsChartEmpty)
	a.statsChartMeta = newWrapLabel("", "dim")
	history.Append(a.statsChartMeta)
	statsExportRow, _ := a.chartExportControls("stats", a.statsChart)
	history.Append(statsExportRow)
	box.Append(history)

	a.statsPeaksBox, a.statsPeaksEmpty =
		func() (*gtkui.Box, *gtkui.Label) {
			_, rows, empty := a.statsList(box, "stats.peaksTitle", "stats.loading", false)
			return rows, empty
		}()
	_, a.statsIfaceBox, a.statsIfaceEmpty = a.statsList(box, "stats.interfacesTitle", "stats.loading", false)
	a.statsDestSummary, a.statsDestBox, a.statsDestEmpty =
		a.statsList(box, "stats.destTitle", "stats.loading", true)
	_, a.statsProtoBox, a.statsProtoEmpty = a.statsList(box, "stats.protoTitle", "stats.loading", false)
	a.statsBucketSummary, a.statsBucketBox, a.statsBucketEmpty =
		a.statsList(box, "stats.bucketsTitle", "stats.loading", true)
	_, a.statsEventBox, a.statsEventEmpty = a.statsList(box, "stats.eventTitle", "stats.loading", false)

	limits := titledCard(a.tr("stats.limitsTitle"))
	limits.Append(newWrapLabel(a.tr("stats.limitsBody"), "dim"))
	limits.Append(newWrapLabel(a.tr("stats.note"), "dim"))
	box.Append(limits)

	export := titledCard(a.tr("stats.export"))
	export.Append(newWrapLabel(a.tr("stats.exportBody"), "dim"))
	export.Append(newLabel(a.tr("stats.exportDir"), "input-label"))
	a.statsExportEntry = gtkui.NewEntry(defaultStatsExportDir(a.dataDir))
	export.Append(a.statsExportEntry)
	buttons := gtkui.NewBox(false, 8)
	csvBtn := gtkui.NewButtonWithLabel(a.tr("stats.exportCSV"))
	csvBtn.ConnectClicked(func() { a.exportStats("csv") })
	jsonBtn := gtkui.NewButtonWithLabel(a.tr("stats.exportJSON"))
	jsonBtn.ConnectClicked(func() { a.exportStats("json") })
	buttons.Append(csvBtn)
	buttons.Append(jsonBtn)
	export.Append(buttons)
	a.statsExportStatus = newWrapLabel("", "dim")
	export.Append(a.statsExportStatus)
	export.Append(newWrapLabel(a.tr("stats.exportNote"), "dim"))
	box.Append(export)
	return box
}

// updateStats fills the three current-summary cards from the live snapshot.
func (a *app) updateStats(snap dashboard.Snapshot) {
	if a.stUsage == nil || a.stEvents == nil || a.stPing == nil {
		return
	}
	u := snap.Usage
	a.stUsage.SetText(a.tr("stats.usageBody",
		dashboard.FormatBytes(u.DayRxBytes), dashboard.FormatBytes(u.DayTxBytes),
		dashboard.FormatBytes(u.MonthRxBytes), dashboard.FormatBytes(u.MonthTxBytes),
		dashboard.FormatBytes(u.ProjRxBytes), dashboard.FormatBytes(u.ProjTxBytes)))
	a.stEvents.SetText(a.tr("stats.eventsBody", snap.EventsOpen, snap.Events24h))

	var okCount int
	var sum, minRTT, maxRTT float64
	for _, p := range snap.Ping {
		if !p.OK {
			continue
		}
		if okCount == 0 || p.RTTMS < minRTT {
			minRTT = p.RTTMS
		}
		if okCount == 0 || p.RTTMS > maxRTT {
			maxRTT = p.RTTMS
		}
		sum += p.RTTMS
		okCount++
	}
	if okCount == 0 {
		a.stPing.SetText(a.tr("stats.noPing"))
		return
	}
	l := a.prefs.Language
	a.stPing.SetText(a.tr("stats.pingBody",
		l.decimal(minRTT), l.decimal(sum/float64(okCount)), l.decimal(maxRTT), okCount))
}

// stopStats cancels an in-flight history load and invalidates its callback.
func (a *app) stopStats() {
	a.statsSeq++
	if a.statsCancel != nil {
		a.statsCancel()
		a.statsCancel = nil
	}
	a.statsLoading = false
}

// maybeLoadStats loads the history when the page is visible and the data is
// missing or older than statsAutoReload. It is called from the refresh tick.
func (a *app) maybeLoadStats(now time.Time) {
	if a.current != "statistics" || a.st == nil || a.statsLoading {
		return
	}
	if a.statsSnap == nil || a.statsLoadedAt.IsZero() ||
		now.Sub(a.statsLoadedAt) >= statsAutoReload {
		a.loadStats(now)
	}
}

// loadStats computes the selected range in the background and renders it on
// the GTK thread when it finishes.
func (a *app) loadStats(now time.Time) {
	if a.st == nil || a.statsPreset < 0 || a.statsPreset >= len(statsPresets) {
		return
	}
	a.stopStats()
	seq := a.statsSeq
	req := statsRequest(statsPresets[a.statsPreset], now)
	ctx, cancel := context.WithTimeout(context.Background(), statsLoadTimeout)
	a.statsCancel = cancel
	a.statsLoading = true
	a.setStatsStatus(a.tr("stats.loading"), false)
	if a.statsReloadBtn != nil {
		a.statsReloadBtn.SetSensitive(false)
	}
	reader := a.st.Reader()
	go func() {
		snap, err := stats.Compute(ctx, reader, req)
		gtkui.IdleAdd(func() {
			if a.statsSeq != seq || a.statsStatus == nil {
				return
			}
			a.statsLoading = false
			a.statsCancel = nil
			if a.statsReloadBtn != nil {
				a.statsReloadBtn.SetSensitive(true)
			}
			if err != nil {
				a.setStatsStatus(a.tr("stats.loadError", err.Error()), true)
				return
			}
			a.statsSnap = &snap
			a.statsLoadedAt = snap.GeneratedAt
			a.setStatsStatus(a.tr("stats.loadedAt",
				a.prefs.Language.dateTime(snap.GeneratedAt)), false)
			a.renderStats()
		})
	}()
}

// setStatsStatus updates the history status line and its error style.
func (a *app) setStatsStatus(text string, isErr bool) {
	if a.statsStatus == nil {
		return
	}
	a.statsStatus.SetText(text)
	a.statsStatus.RemoveCSSClass("bad")
	a.statsStatus.RemoveCSSClass("dim")
	if isErr {
		a.statsStatus.AddCSSClass("bad")
	} else {
		a.statsStatus.AddCSSClass("dim")
	}
}

// clearStatsView empties the history widgets and shows emptyKey in every
// empty-state label. It is used while loading and when there is no store.
func (a *app) clearStatsView(emptyKey string) {
	if a.statsChart == nil {
		return
	}
	emptyText := a.tr(emptyKey)
	a.statsChart.SetVisible(false)
	a.statsChartMeta.SetText("")
	a.statsChartEmpty.SetText(emptyText)
	a.statsChartEmpty.SetVisible(true)
	a.statsBucketSummary.SetText("")
	a.statsBucketSummary.SetVisible(false)
	a.statsBucketRows = renderStatsRows(a.statsBucketBox, a.statsBucketRows, nil)
	a.statsBucketEmpty.SetText(emptyText)
	a.statsBucketEmpty.SetVisible(true)
	a.statsPeaksRows = renderStatsRows(a.statsPeaksBox, a.statsPeaksRows, nil)
	a.statsPeaksEmpty.SetText(emptyText)
	a.statsPeaksEmpty.SetVisible(true)
	a.statsIfaceRows = renderStatsRows(a.statsIfaceBox, a.statsIfaceRows, nil)
	a.statsIfaceEmpty.SetText(emptyText)
	a.statsIfaceEmpty.SetVisible(true)
	a.statsDestSummary.SetText("")
	a.statsDestSummary.SetVisible(false)
	a.statsDestRows = renderStatsRows(a.statsDestBox, a.statsDestRows, nil)
	a.statsDestEmpty.SetText(emptyText)
	a.statsDestEmpty.SetVisible(true)
	a.statsProtoRows = renderStatsRows(a.statsProtoBox, a.statsProtoRows, nil)
	a.statsProtoEmpty.SetText(emptyText)
	a.statsProtoEmpty.SetVisible(true)
	a.statsEventRows = renderStatsRows(a.statsEventBox, a.statsEventRows, nil)
	a.statsEventEmpty.SetText(emptyText)
	a.statsEventEmpty.SetVisible(true)
}

// renderStats draws the cached history snapshot into every widget.
func (a *app) renderStats() {
	if a.statsSnap == nil || a.statsChart == nil {
		return
	}
	s := *a.statsSnap
	if s.Empty() {
		a.clearStatsView("stats.noHistory")
		return
	}
	a.renderStatsChart(s)
	a.renderStatsBuckets(s)
	a.renderStatsPeaks(s)
	a.renderStatsInterfaces(s)
	a.renderStatsDestinations(s)
	a.renderStatsProtocols(s)
	a.renderStatsEvents(s)
}

func (a *app) renderStatsChart(s stats.Snapshot) {
	rx := make([]float64, len(s.Buckets))
	tx := make([]float64, len(s.Buckets))
	var maxBytes uint64
	for i, b := range s.Buckets {
		rx[i] = float64(b.RxBytes)
		tx[i] = float64(b.TxBytes)
		if b.RxBytes > maxBytes {
			maxBytes = b.RxBytes
		}
		if b.TxBytes > maxBytes {
			maxBytes = b.TxBytes
		}
	}
	l := a.prefs.Language
	labels := make([]string, len(s.Buckets))
	for i, b := range s.Buckets {
		labels[i] = l.statsBucketStart(s.Granularity, b.Start)
	}
	a.statsChart.SetLabels(labels)
	if maxBytes > 0 {
		a.statsChart.SetSeries(rx, tx, chartAxisMax(float64(maxBytes)))
		a.statsChart.SetVisible(true)
		a.statsChartEmpty.SetVisible(false)
	} else {
		a.statsChart.SetVisible(false)
		a.statsChartEmpty.SetText(a.tr("stats.noTraffic"))
		a.statsChartEmpty.SetVisible(true)
	}
	a.statsChartMeta.SetText(a.tr("stats.chartMeta",
		dashboard.FormatBytes(s.TotalRxBytes), dashboard.FormatBytes(s.TotalTxBytes),
		len(s.Buckets)))
	a.statsChartMeta.SetVisible(true)
}

func (a *app) renderStatsBuckets(s stats.Snapshot) {
	l := a.prefs.Language
	items := make([]statsRowData, 0, min(len(s.Buckets), maxStatsBucketRows))
	for i := len(s.Buckets) - 1; i >= 0 && len(items) < maxStatsBucketRows; i-- {
		b := s.Buckets[i]
		items = append(items, statsRowData{
			title:  l.statsBucketTitle(s.Granularity, b),
			detail: l.statsBucketDetail(b),
		})
	}
	switch {
	case len(s.Buckets) == 0:
		a.statsBucketSummary.SetText("")
		a.statsBucketSummary.SetVisible(false)
	case len(items) < len(s.Buckets):
		a.statsBucketSummary.SetText(a.tr("stats.bucketsTruncated", len(items), len(s.Buckets)))
		a.statsBucketSummary.SetVisible(true)
	default:
		a.statsBucketSummary.SetText(a.tr("stats.bucketsSummary", len(s.Buckets)))
		a.statsBucketSummary.SetVisible(true)
	}
	a.statsBucketRows = renderStatsRows(a.statsBucketBox, a.statsBucketRows, items)
	a.statsBucketEmpty.SetText(a.tr("stats.bucketsEmpty"))
	a.statsBucketEmpty.SetVisible(len(items) == 0)
}

func (a *app) renderStatsPeaks(s stats.Snapshot) {
	l := a.prefs.Language
	p := s.Peaks
	items := make([]statsRowData, 0, 8)
	addPeak := func(titleKey string, peak *stats.Peak, format func(float64) string) {
		if peak == nil {
			return
		}
		items = append(items, statsRowData{
			title:  a.tr(titleKey),
			detail: l.statsPeakDetail(peak, format(peak.Value)),
		})
	}
	ms := func(v float64) string { return a.tr("stats.msValue", l.decimal(v)) }
	pct := func(v float64) string { return a.tr("stats.percentValue", l.decimal(v)) }
	addPeak("stats.peakRxRate", p.RxRate, dashboard.FormatRate)
	addPeak("stats.peakTxRate", p.TxRate, dashboard.FormatRate)
	addPeak("stats.peakPingRTT", p.PingRTT, ms)
	addPeak("stats.peakPingLoss", p.PingLoss, pct)
	addPeak("stats.peakDNS", p.DNSDuration, ms)
	addPeak("stats.peakHTTP", p.HTTPDuration, ms)
	if p.BusiestBucket != nil {
		items = append(items, statsRowData{
			title: a.tr("stats.peakBusiest"),
			detail: l.statsBucketPeakDetail(s.Granularity, p.BusiestBucket,
				dashboard.FormatBytes(p.BusiestBucket.Value)),
		})
	}
	if p.MostEvents != nil {
		items = append(items, statsRowData{
			title: a.tr("stats.peakMostEvents"),
			detail: l.statsBucketPeakDetail(s.Granularity, p.MostEvents,
				a.tr("stats.eventsCount", int(p.MostEvents.Value))),
		})
	}
	a.statsPeaksRows = renderStatsRows(a.statsPeaksBox, a.statsPeaksRows, items)
	a.statsPeaksEmpty.SetText(a.tr("stats.peaksEmpty"))
	a.statsPeaksEmpty.SetVisible(len(items) == 0)
}

func (a *app) renderStatsInterfaces(s stats.Snapshot) {
	l := a.prefs.Language
	items := make([]statsRowData, 0, len(s.Interfaces))
	for _, st := range s.Interfaces {
		items = append(items, statsRowData{title: st.Name, detail: l.statsInterfaceDetail(st)})
	}
	a.statsIfaceRows = renderStatsRows(a.statsIfaceBox, a.statsIfaceRows, items)
	a.statsIfaceEmpty.SetText(a.tr("stats.interfacesEmpty"))
	a.statsIfaceEmpty.SetVisible(len(items) == 0)
}

func (a *app) renderStatsDestinations(s stats.Snapshot) {
	l := a.prefs.Language
	items := make([]statsRowData, 0, min(len(s.Destinations), maxStatsDestinationRows))
	for _, d := range s.Destinations {
		if len(items) >= maxStatsDestinationRows {
			break
		}
		items = append(items, statsRowData{
			title:  statsProtocolTitle(d.Protocol) + " · " + d.Target,
			detail: l.statsDestinationDetail(d),
		})
	}
	if len(s.Destinations) == 0 {
		a.statsDestSummary.SetText("")
		a.statsDestSummary.SetVisible(false)
	} else {
		summary := a.tr("stats.destCount", len(s.Destinations))
		if len(items) < len(s.Destinations) {
			summary = joinNonEmpty(" · ", summary, a.tr("stats.truncated", len(items)))
		}
		a.statsDestSummary.SetText(summary)
		a.statsDestSummary.SetVisible(true)
	}
	a.statsDestRows = renderStatsRows(a.statsDestBox, a.statsDestRows, items)
	a.statsDestEmpty.SetText(a.tr("stats.destEmpty"))
	a.statsDestEmpty.SetVisible(len(items) == 0)
}

func (a *app) renderStatsProtocols(s stats.Snapshot) {
	l := a.prefs.Language
	items := make([]statsRowData, 0, len(s.Protocols))
	for _, p := range s.Protocols {
		items = append(items, statsRowData{
			title:  statsProtocolTitle(p.Protocol),
			detail: l.statsProtocolDetail(p),
		})
	}
	a.statsProtoRows = renderStatsRows(a.statsProtoBox, a.statsProtoRows, items)
	a.statsProtoEmpty.SetText(a.tr("stats.protoEmpty"))
	a.statsProtoEmpty.SetVisible(len(items) == 0)
}

func (a *app) renderStatsEvents(s stats.Snapshot) {
	l := a.prefs.Language
	items := make([]statsRowData, 0, min(len(s.Events), maxStatsEventRows))
	for _, e := range s.Events {
		if len(items) >= maxStatsEventRows {
			break
		}
		items = append(items, statsRowData{
			title:  l.eventTitle(e.Type),
			detail: l.statsEventDetail(e),
		})
	}
	a.statsEventRows = renderStatsRows(a.statsEventBox, a.statsEventRows, items)
	a.statsEventEmpty.SetText(a.tr("stats.eventEmpty"))
	a.statsEventEmpty.SetVisible(len(items) == 0)
}

// defaultStatsExportDir is the initial folder shown in the export card.
func defaultStatsExportDir(dataDir string) string {
	if dataDir == "" {
		return "exports"
	}
	return filepath.Join(dataDir, "exports")
}

// statsExportName builds the generated file name of an export.
func statsExportName(s stats.Snapshot, ext string) string {
	return fmt.Sprintf("stats-%s-%s.%s", s.Granularity,
		s.GeneratedAt.UTC().Format("20060102-150405"), ext)
}

// saveStatsFile writes a CSV or JSON export atomically: a temporary file in
// the destination folder is renamed into place on success.
func saveStatsFile(path string, s stats.Snapshot, format string) error {
	var write func(io.Writer) error
	switch format {
	case "csv":
		write = func(w io.Writer) error { return stats.WriteCSV(w, s) }
	case "json":
		write = func(w io.Writer) error { return stats.WriteJSON(w, s) }
	default:
		return fmt.Errorf("unknown stats export format %q", format)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create export folder: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".stats-*."+format)
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	if err := write(tmp); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write export: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close export: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace export: %w", err)
	}
	return nil
}

// exportStats saves the cached history snapshot in the selected format inside
// the folder written in the export entry.
func (a *app) exportStats(format string) {
	if a.statsExportEntry == nil || a.statsExportStatus == nil {
		return
	}
	dir := strings.TrimSpace(a.statsExportEntry.GetText())
	if dir == "" {
		a.setStatsExportStatus(a.tr("stats.exportEmptyPath"), true)
		return
	}
	if a.statsSnap == nil {
		a.setStatsExportStatus(a.tr("stats.exportNoData"), true)
		return
	}
	path := filepath.Join(dir, statsExportName(*a.statsSnap, format))
	if err := saveStatsFile(path, *a.statsSnap, format); err != nil {
		a.setStatsExportStatus(a.tr("stats.exportError", err.Error()), true)
		return
	}
	a.setStatsExportStatus(a.tr("stats.exported", path), false)
}

// setStatsExportStatus updates the export outcome line and its style.
func (a *app) setStatsExportStatus(text string, isErr bool) {
	if a.statsExportStatus == nil {
		return
	}
	a.statsExportStatus.SetText(text)
	a.statsExportStatus.RemoveCSSClass("bad")
	a.statsExportStatus.RemoveCSSClass("dim")
	if isErr {
		a.statsExportStatus.AddCSSClass("bad")
	} else {
		a.statsExportStatus.AddCSSClass("dim")
	}
}
