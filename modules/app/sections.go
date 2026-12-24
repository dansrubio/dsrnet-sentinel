// modules/app/sections.go
// The monitoring pages (overview, network, connections, processes, routes, neighbors, devices, traffic) and refresh.
// Used by window.go; depends on text.go, i18n.go, modules/dashboard and the minimal GTK binding (gtkui).
package main

import (
	"fmt"
	"math"
	"net"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// maxConnectionRows caps how many sockets are rendered; the summary says when
// the list is cut. Widgets are reused, so the cap also bounds the layout.
const maxConnectionRows = 200

// maxProcessRows caps how many processes are rendered; the summary says when
// the list is cut.
const maxProcessRows = 200

// maxRouteRows caps how many routes are rendered; the summary says when the
// list is cut.
const maxRouteRows = 200

// maxNeighborRows caps how many neighbour entries are rendered; the summary
// says when the list is cut.
const maxNeighborRows = 200

// --- small widget helpers ---------------------------------------------------

// newLabel builds a left-aligned label, optionally with a CSS class.
func newLabel(text, class string) *gtkui.Label {
	l := gtkui.NewLabel(text)
	l.SetXAlign(0)
	for _, c := range strings.Fields(class) {
		l.AddCSSClass(c)
	}
	return l
}

// pageBox is the padded vertical container of a section page.
func pageBox() *gtkui.Box {
	box := gtkui.NewBox(true, 12)
	box.SetMarginTop(20)
	box.SetMarginBottom(20)
	box.SetMarginStart(28)
	box.SetMarginEnd(28)
	box.SetHExpand(true)
	box.SetVExpand(true)
	return box
}

// page is a pageBox headed by the title and subtitle of the named section.
func (a *app) page(name string) *gtkui.Box {
	box := pageBox()
	head := gtkui.NewBox(true, 2)
	head.Append(newLabel(a.tr("nav."+name), "page-title"))
	head.Append(newWrapLabel(a.tr("sub."+name), "dim"))
	box.Append(head)
	return box
}

// card is the rounded surface every block of content sits on.
func card() *gtkui.Box {
	box := gtkui.NewBox(true, 8)
	box.AddCSSClass("card")
	return box
}

// titledCard is a card with a heading.
func titledCard(title string) *gtkui.Box {
	box := card()
	box.Append(newLabel(title, "card-title"))
	return box
}

// newWrapLabel is newLabel for text that may need several lines.
func newWrapLabel(text, class string) *gtkui.Label {
	l := newLabel(text, class)
	l.SetWrap(true)
	return l
}

// scrolledPage wraps a section container in its own scrolling page.
func scrolledPage(child *gtkui.Box) *gtkui.ScrolledWindow {
	sw := gtkui.NewScrolledWindow()
	sw.SetChild(child)
	return sw
}

// valueRow is a simple "label on the left, number on the right" line used
// for rates and accumulated usage instead of progress bars.
type valueRow struct {
	label *gtkui.Label
	value *gtkui.Label
}

func newValueRow(kind string) valueRow {
	label := newLabel("", "dim")
	value := newLabel("", kind)
	value.SetXAlign(1)
	label.SetHExpand(true)
	return valueRow{label: label, value: value}
}

// chartHeadroom scales the vertical axis above the observed peak so spline
// overshoot, hover rings and the highest grid line remain inside the box.
const chartHeadroom = 1.2

// chartAxisMax returns the axis ceiling that leaves headroom above peak.
// Missing, non-finite or non-positive peaks fall back to 1.
func chartAxisMax(peak float64) float64 {
	if math.IsNaN(peak) || math.IsInf(peak, 0) || peak <= 0 {
		return 1
	}
	ceiling := peak * chartHeadroom
	if math.IsInf(ceiling, 0) {
		return peak
	}
	return ceiling
}

// newChart creates a chart wired to the current light or dark palette and
// registers its kind so configured thresholds can be applied and refreshed.
func (a *app) newChart(kind string, height int) *gtkui.Chart {
	chart := gtkui.NewChart(height, a.prefs.ChartFill)
	first, second, grid := chartPalette(a.theme)
	chart.SetColors(first, second, grid)
	chart.SetChrome(a.theme.Colors["text"], a.theme.Colors["surface"])
	if a.chartKinds == nil {
		a.chartKinds = make(map[*gtkui.Chart]string)
	}
	a.chartKinds[chart] = kind
	a.charts = append(a.charts, chart)
	a.updateChartThreshold(chart)
	return chart
}

// trafficThresholdBytes returns the configured traffic threshold in bytes per
// second, or 0 when disabled.
func (a *app) trafficThresholdBytes() float64 {
	if a.prefs.TrafficThresholdMib <= 0 {
		return 0
	}
	return a.prefs.TrafficThresholdMib * 1024 * 1024
}

// updateChartThreshold applies the reference line of the chart's kind.
func (a *app) updateChartThreshold(chart *gtkui.Chart) {
	if chart == nil {
		return
	}
	switch a.chartKinds[chart] {
	case "traffic":
		if v := a.trafficThresholdBytes(); v > 0 {
			chart.SetThreshold(v, a.tr("chart.thresholdTraffic", dashboard.FormatRate(v)),
				a.theme.Colors["warn"])
		} else {
			chart.SetThreshold(0, "", "")
		}
	case "latency":
		if v := a.prefs.LatencyThresholdMS; v > 0 {
			label := a.tr("chart.thresholdLatency",
				a.prefs.Language.decimal(v)+" ms")
			chart.SetThreshold(v, label, a.theme.Colors["warn"])
		} else {
			chart.SetThreshold(0, "", "")
		}
	default:
		chart.SetThreshold(0, "", "")
	}
}

// applyChartThresholds refreshes the reference line of every live chart.
func (a *app) applyChartThresholds() {
	for _, c := range a.charts {
		a.updateChartThreshold(c)
	}
}

// chartExportW groups the controls and status line of chart export actions.
type chartExportW struct {
	png, copy *gtkui.Button
	status    *gtkui.Label
}

// chartExportControls builds the PNG/clipboard export row of a chart card.
func (a *app) chartExportControls(kind string, chart *gtkui.Chart) (*gtkui.Box, chartExportW) {
	box := gtkui.NewBox(false, 8)
	status := newWrapLabel("", "dim")
	status.SetHExpand(true)
	png := gtkui.NewButtonWithLabel(a.tr("chart.exportPNG"))
	png.AddCSSClass("chart-export")
	png.SetTooltipText(a.tr("chart.exportPNGTip", defaultChartExportDir(a.dataDir)))
	png.ConnectClicked(func() { a.exportChartPNG(chart, kind, status) })
	copyBtn := gtkui.NewButtonWithLabel(a.tr("chart.copyPNG"))
	copyBtn.AddCSSClass("chart-export")
	copyBtn.SetTooltipText(a.tr("chart.copyPNGTip"))
	copyBtn.ConnectClicked(func() { a.copyChartPNG(chart, kind, status) })
	box.Append(png)
	box.Append(copyBtn)
	box.Append(status)
	return box, chartExportW{png: png, copy: copyBtn, status: status}
}

// setChartStatus updates the outcome line of a chart export action.
func setChartStatus(status *gtkui.Label, text string, isErr bool) {
	if status == nil {
		return
	}
	status.SetText(text)
	status.RemoveCSSClass("bad")
	status.RemoveCSSClass("dim")
	if isErr {
		status.AddCSSClass("bad")
	} else {
		status.AddCSSClass("dim")
	}
}

// exportChartPNG saves a chart image into the default export folder.
func (a *app) exportChartPNG(chart *gtkui.Chart, kind string, status *gtkui.Label) {
	if chart == nil || !chart.HasData() {
		setChartStatus(status, a.tr("chart.exportNoData"), true)
		return
	}
	width, height := chartExportSize(kind)
	data, err := chart.ExportPNG(width, height)
	if err != nil {
		setChartStatus(status, a.tr("chart.exportError", err.Error()), true)
		return
	}
	path, err := saveChartPNG(defaultChartExportDir(a.dataDir), kind, data, time.Now())
	if err != nil {
		setChartStatus(status, a.tr("chart.exportError", err.Error()), true)
		return
	}
	setChartStatus(status, a.tr("chart.exported", path), false)
}

// copyChartPNG copies a chart image to the display clipboard.
func (a *app) copyChartPNG(chart *gtkui.Chart, kind string, status *gtkui.Label) {
	if chart == nil || !chart.HasData() {
		setChartStatus(status, a.tr("chart.exportNoData"), true)
		return
	}
	width, height := chartExportSize(kind)
	if err := chart.CopyPNG(width, height); err != nil {
		setChartStatus(status, a.tr("chart.copyError", err.Error()), true)
		return
	}
	setChartStatus(status, a.tr("chart.copied"), false)
}

func (r valueRow) box() *gtkui.Box {
	box := gtkui.NewBox(false, 12)
	box.Append(r.label)
	box.Append(r.value)
	return box
}

func setStateClass(l *gtkui.Label, ok bool) {
	if ok {
		l.RemoveCSSClass("bad")
		l.AddCSSClass("ok")
	} else {
		l.RemoveCSSClass("ok")
		l.AddCSSClass("bad")
	}
}

// trafficChartW is the reusable traffic chart card of the overview and
// traffic pages. The big current values sit to the left of the chart.
type trafficChartW struct {
	chart        *gtkui.Chart
	empty        *gtkui.Label
	meta         *gtkui.Label
	rxNow, txNow *gtkui.Label
}

// metricTile builds one large coloured metric box for the left side of a chart.
func metricTile(title, valueClass string) (*gtkui.Box, *gtkui.Label) {
	tile := gtkui.NewBox(true, 4)
	tile.AddCSSClass("metric-tile")
	tile.SetVExpand(true)
	tile.Append(newLabel(title, "dim"))
	value := newLabel("—", "metric-value "+valueClass)
	tile.Append(value)
	return tile, value
}

// addTrafficChart appends a download/upload chart card to box.
func (a *app) addTrafficChart(box *gtkui.Box, titleKey, subKey string) trafficChartW {
	block := titledCard(a.tr(titleKey))
	block.AddCSSClass("chart-card")
	block.SetVExpand(true)
	block.Append(newWrapLabel(a.tr(subKey), "dim"))
	block.Append(newWrapLabel(a.tr("chart.hint"), "dim"))

	body := gtkui.NewBox(false, 20)
	body.SetVExpand(true)
	left := gtkui.NewBox(true, 12)
	left.SetSizeRequest(230, -1)
	left.SetHomogeneous(true)
	left.SetVExpand(true)
	rxTile, rxNow := metricTile("↓ "+a.tr("chart.legendRx"), "rx")
	txTile, txNow := metricTile("↑ "+a.tr("chart.legendTx"), "tx")
	left.Append(rxTile)
	left.Append(txTile)

	right := gtkui.NewBox(true, 6)
	right.SetHExpand(true)
	right.SetVExpand(true)
	chart := a.newChart("traffic", 220)
	chart.SetValueFormat(dashboard.FormatRate,
		"↓ "+a.tr("chart.legendRx"), "↑ "+a.tr("chart.legendTx"))
	chart.SetVisible(false)
	right.Append(chart)
	empty := newWrapLabel(a.tr("chart.empty"), "dim")
	right.Append(empty)
	meta := newWrapLabel("", "dim")
	right.Append(meta)
	exportRow, _ := a.chartExportControls("traffic", chart)
	right.Append(exportRow)

	body.Append(left)
	body.Append(right)
	block.Append(body)
	box.Append(block)
	return trafficChartW{chart: chart, empty: empty, meta: meta, rxNow: rxNow, txNow: txNow}
}

// updateTrafficChart redraws a traffic chart from the stored history.
func (a *app) updateTrafficChart(c trafficChartW, history []dashboard.TrafficPoint) {
	if c.chart == nil {
		return
	}
	if len(history) == 0 {
		c.chart.SetVisible(false)
		c.empty.SetVisible(true)
		c.meta.SetText("")
		c.rxNow.SetText("—")
		c.txNow.SetText("—")
		return
	}
	rx := make([]float64, len(history))
	tx := make([]float64, len(history))
	labels := make([]string, len(history))
	var max, peakRx, peakTx float64
	for i, p := range history {
		rx[i], tx[i] = p.RxRate, p.TxRate
		labels[i] = clockLabel(p.At)
		if p.RxRate > peakRx {
			peakRx = p.RxRate
		}
		if p.TxRate > peakTx {
			peakTx = p.TxRate
		}
		if p.RxRate > max {
			max = p.RxRate
		}
		if p.TxRate > max {
			max = p.TxRate
		}
	}
	c.chart.SetLabels(labels)
	c.chart.SetSeries(rx, tx, chartAxisMax(max))
	c.chart.SetVisible(true)
	c.empty.SetVisible(false)
	last := history[len(history)-1]
	c.rxNow.SetText(dashboard.FormatRate(last.RxRate))
	c.txNow.SetText(dashboard.FormatRate(last.TxRate))
	c.meta.SetText(a.tr("chart.trafficMeta", len(history),
		dashboard.FormatRate(peakRx), dashboard.FormatRate(peakTx)))
}

// latencyChartW is the ping latency history chart card.
type latencyChartW struct {
	chart *gtkui.Chart
	empty *gtkui.Label
	meta  *gtkui.Label
	now   *gtkui.Label
}

// addLatencyChart appends the latency history chart card to box.
func (a *app) addLatencyChart(box *gtkui.Box) latencyChartW {
	block := titledCard(a.tr("chart.latencyTitle"))
	block.AddCSSClass("chart-card")
	block.SetVExpand(true)
	block.Append(newWrapLabel(a.tr("chart.latencySub"), "dim"))
	block.Append(newWrapLabel(a.tr("chart.hint"), "dim"))

	body := gtkui.NewBox(false, 20)
	body.SetVExpand(true)
	left := gtkui.NewBox(true, 12)
	left.SetSizeRequest(230, -1)
	left.SetVExpand(true)
	tile, now := metricTile("● "+a.tr("chart.legendLatency"), "accent")
	left.Append(tile)

	right := gtkui.NewBox(true, 6)
	right.SetHExpand(true)
	right.SetVExpand(true)
	chart := a.newChart("latency", 180)
	l := a.prefs.Language
	chart.SetValueFormat(func(v float64) string { return l.decimal(v) + " ms" },
		a.tr("chart.legendLatency"), "")
	chart.SetVisible(false)
	right.Append(chart)
	empty := newWrapLabel(a.tr("chart.empty"), "dim")
	right.Append(empty)
	meta := newWrapLabel("", "dim")
	right.Append(meta)
	exportRow, _ := a.chartExportControls("latency", chart)
	right.Append(exportRow)

	body.Append(left)
	body.Append(right)
	block.Append(body)
	box.Append(block)
	return latencyChartW{chart: chart, empty: empty, meta: meta, now: now}
}

// updateLatencyChart redraws the average latency history.
func (a *app) updateLatencyChart(c latencyChartW, history []dashboard.LatencyPoint) {
	if c.chart == nil {
		return
	}
	if len(history) == 0 {
		c.chart.SetVisible(false)
		c.empty.SetVisible(true)
		c.meta.SetText("")
		c.now.SetText("—")
		return
	}
	values := make([]float64, len(history))
	labels := make([]string, len(history))
	max := 0.0
	for i, p := range history {
		values[i] = p.RTTMS
		labels[i] = clockLabel(p.At)
		if p.RTTMS > max {
			max = p.RTTMS
		}
	}
	c.chart.SetLabels(labels)
	c.chart.SetSeries(values, nil, chartAxisMax(max))
	c.chart.SetVisible(true)
	c.empty.SetVisible(false)
	l := a.prefs.Language
	c.now.SetText(l.decimal(history[len(history)-1].RTTMS) + " ms")
	c.meta.SetText(a.tr("chart.latencyMeta", len(history), l.decimal(max)))
}

// --- Overview ----------------------------------------------------------------

// ipAddress is one copyable address inside an IP group card.
type ipAddress struct {
	display, ip, family string
}

// ipGroup is one network or connection box of the overview IP section: the
// public internet address or the addresses of one local interface.
type ipGroup struct {
	key, title, subtitle, icon string
	addresses                  []ipAddress
}

// ipFamily names the address family of a literal IP, or "" when invalid.
func ipFamily(ip string) string {
	parsed := net.ParseIP(ip)
	switch {
	case parsed == nil:
		return ""
	case parsed.To4() != nil:
		return "IPv4"
	default:
		return "IPv6"
	}
}

// ifaceIcon picks a representative icon from the interface name.
func ifaceIcon(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.HasPrefix(n, "wl"):
		return "network-wireless-symbolic"
	case strings.HasPrefix(n, "tun"), strings.HasPrefix(n, "tap"), strings.HasPrefix(n, "wg"),
		strings.HasPrefix(n, "nordlynx"), strings.HasPrefix(n, "tailscale"),
		strings.HasPrefix(n, "zt"), strings.HasPrefix(n, "ppp"):
		return "network-vpn-symbolic"
	default:
		return "network-wired-symbolic"
	}
}

// ipGroups groups the public address and each local interface into cards.
// Non-loopback interfaces come first and the loopback one last.
func (a *app) ipGroups(snap dashboard.Snapshot) []ipGroup {
	groups := make([]ipGroup, 0, len(snap.Interfaces)+1)
	if snap.PublicIP != "" {
		sub := a.tr("overview.publicSub")
		if snap.Geo != "" {
			sub = a.tr("overview.location", snap.Geo)
		}
		groups = append(groups, ipGroup{
			key:      "public",
			title:    a.tr("overview.publicNetwork"),
			subtitle: sub,
			icon:     "network-workgroup-symbolic",
			addresses: []ipAddress{{
				display: snap.PublicIP, ip: snap.PublicIP, family: ipFamily(snap.PublicIP),
			}},
		})
	}
	var loop []ipGroup
	for _, f := range snap.Interfaces {
		if f.Info == nil {
			continue
		}
		addrs := make([]ipAddress, 0, len(f.Info.Addrs))
		for _, raw := range f.Info.Addrs {
			ip := hostOnly(raw)
			if ip == "" {
				continue
			}
			addrs = append(addrs, ipAddress{display: ip, ip: ip, family: ipFamily(ip)})
		}
		if len(addrs) == 0 {
			continue
		}
		group := ipGroup{
			key:       f.Iface,
			title:     f.Iface,
			subtitle:  a.prefs.Language.ifaceSummary(f.Info),
			icon:      ifaceIcon(f.Iface),
			addresses: addrs,
		}
		if strings.HasPrefix(f.Iface, "lo") {
			loop = append(loop, group)
		} else {
			groups = append(groups, group)
		}
	}
	return append(groups, loop...)
}

// ipGroupsSignature encodes the rendered groups so the flow box is only
// rebuilt when their content actually changes.
func ipGroupsSignature(groups []ipGroup) string {
	var b strings.Builder
	for _, g := range groups {
		b.WriteString(g.key)
		b.WriteByte(0)
		b.WriteString(g.title)
		b.WriteByte(0)
		b.WriteString(g.subtitle)
		b.WriteByte(0)
		b.WriteString(g.icon)
		b.WriteByte(0)
		for _, addr := range g.addresses {
			b.WriteString(addr.display)
			b.WriteByte(0)
			b.WriteString(addr.ip)
			b.WriteByte(0)
			b.WriteString(addr.family)
			b.WriteByte(0)
		}
		b.WriteByte(1)
	}
	return b.String()
}

// newIPGroupCard builds the card of one IP group with one copy chip per address.
func (a *app) newIPGroupCard(g ipGroup) *gtkui.Box {
	box := card()
	box.AddCSSClass("ip-card")
	box.SetSizeRequest(240, -1)

	head := gtkui.NewBox(false, 8)
	icon := gtkui.NewImageFromIconName(g.icon)
	icon.AddCSSClass("stat-icon")
	head.Append(icon)
	title := newLabel(g.title, "row-title")
	title.SetHExpand(true)
	head.Append(title)
	box.Append(head)
	if g.subtitle != "" {
		box.Append(newWrapLabel(g.subtitle, "dim"))
	}
	for _, addr := range g.addresses {
		btn := gtkui.NewButton()
		btn.AddCSSClass("ip-chip")
		btn.SetHExpand(true)
		content := gtkui.NewBox(false, 8)
		value := newLabel(addr.display, "row-title")
		value.SetHExpand(true)
		content.Append(value)
		content.Append(gtkui.NewImageFromIconName("edit-copy-symbolic"))
		btn.SetChild(content)
		btn.SetTooltipText(a.tr("overview.copyTooltip", addr.display))
		ip := addr.ip
		btn.ConnectClicked(func() { a.copyIP(ip) })
		box.Append(btn)
	}
	return box
}

// copyIP copies one address to the clipboard and confirms it in the card.
func (a *app) copyIP(ip string) {
	a.win.CopyText(ip)
	if a.copyNote != nil {
		a.copyNote.SetText(a.tr("overview.copied", ip))
	}
}

// updateIPs refreshes the grouped public and local address cards.
func (a *app) updateIPs(snap dashboard.Snapshot) {
	groups := a.ipGroups(snap)
	sig := ipGroupsSignature(groups)
	if a.ipFlow != nil && sig != a.ipSig {
		a.ipSig = sig
		a.ipFlow.Clear()
		for _, g := range groups {
			a.ipFlow.Append(a.newIPGroupCard(g))
		}
		if a.copyNote != nil {
			a.copyNote.SetText(a.tr("overview.ipsHint"))
		}
	}
	hasEntries := len(groups) > 0
	if a.ipFlow != nil {
		a.ipFlow.SetVisible(hasEntries)
	}
	if a.ipEmpty != nil {
		a.ipEmpty.SetVisible(!hasEntries)
	}
	if a.copyNote != nil {
		a.copyNote.SetVisible(hasEntries)
	}
}

func (a *app) buildResumen() *gtkui.Box {
	box := a.page("overview")

	a.resErrorCard = card()
	a.resErrorCard.AddCSSClass("error-card")
	a.resError = newWrapLabel("", "bad")
	a.resErrorCard.Append(a.resError)
	a.resErrorCard.SetVisible(false)
	box.Append(a.resErrorCard)

	stats := cardRow()
	a.resIfaces = a.addStat(stats, a.tr("overview.interfaces"), "network-wired-symbolic")
	a.resDevices = a.addStat(stats, a.tr("overview.devices"), "computer-symbolic")
	a.resEvents = a.addStat(stats, a.tr("overview.events"), "dialog-warning-symbolic")
	box.Append(stats)

	today := cardRow()
	a.resDayRx = a.addStat(today, "↓ "+a.tr("overview.dayRx"), "go-down-symbolic")
	a.resDayTx = a.addStat(today, "↑ "+a.tr("overview.dayTx"), "go-up-symbolic")
	box.Append(today)

	a.resChart = a.addTrafficChart(box, "chart.trafficTitle", "chart.trafficSub")

	ips := titledCard(a.tr("overview.ips"))
	a.ipFlow = gtkui.NewFlowBox()
	ips.Append(a.ipFlow)
	a.ipEmpty = newWrapLabel(a.tr("overview.ipsEmpty"), "dim")
	ips.Append(a.ipEmpty)
	a.copyNote = newWrapLabel(a.tr("overview.ipsHint"), "dim")
	ips.Append(a.copyNote)
	box.Append(ips)
	return box
}

// cardRow lays out cards side by side with equal widths.
func cardRow() *gtkui.Box {
	row := gtkui.NewBox(false, 14)
	row.SetHomogeneous(true)
	return row
}

func (a *app) addStat(parent *gtkui.Box, title, icon string) *gtkui.Label {
	col := card()
	col.AddCSSClass("stat-card")
	head := gtkui.NewBox(false, 8)
	if icon != "" {
		img := gtkui.NewImageFromIconName(icon)
		img.AddCSSClass("stat-icon")
		head.Append(img)
	}
	head.Append(newWrapLabel(title, "dim"))
	col.Append(head)
	value := newLabel("—", "stat-value")
	col.Append(value)
	parent.Append(col)
	return value
}

func (a *app) updateResumen(snap dashboard.Snapshot) {
	a.updateIPs(snap)
	a.updateTrafficChart(a.resChart, snap.Traffic)
	a.resIfaces.SetText(fmt.Sprint(len(snap.Interfaces)))
	a.resDevices.SetText(fmt.Sprint(len(snap.Devices)))
	a.resEvents.SetText(fmt.Sprint(snap.EventsOpen))
	a.resDayRx.SetText(dashboard.FormatBytes(snap.Usage.DayRxBytes))
	a.resDayTx.SetText(dashboard.FormatBytes(snap.Usage.DayTxBytes))
}

// --- Red --------------------------------------------------------------------

type ifaceRowW struct {
	root   *gtkui.Box
	name   *gtkui.Label
	detail *gtkui.Label
	rx, tx valueRow
}

type pingRowW struct {
	root           *gtkui.Box
	target, detail *gtkui.Label
	state          *gtkui.Label
}

func (a *app) buildRed() *gtkui.Box {
	box := a.page("network")
	box.Append(newLabel(a.tr("network.interfaces"), "section-title"))
	a.ifaceBox = gtkui.NewBox(true, 10)
	box.Append(a.ifaceBox)
	a.ifaceEmpty = newWrapLabel(a.tr("network.ifaceEmpty"), "dim")
	box.Append(a.ifaceEmpty)

	a.pingChart = a.addLatencyChart(box)

	box.Append(newLabel(a.tr("network.ping"), "section-title"))
	a.pingBox = gtkui.NewBox(true, 10)
	box.Append(a.pingBox)
	a.pingEmpty = newWrapLabel(a.tr("network.pingEmpty"), "dim")
	box.Append(a.pingEmpty)
	return box
}

func newIfaceRow() ifaceRowW {
	root := card()
	rx, tx := newValueRow("rx"), newValueRow("tx")
	row := ifaceRowW{root: root, name: newLabel("", "row-title"), rx: rx, tx: tx}
	row.detail = newLabel("", "dim")
	row.detail.SetWrap(true)
	root.Append(row.name)
	root.Append(row.detail)
	root.Append(rx.box())
	root.Append(tx.box())
	return row
}

func newPingRow() pingRowW {
	root := card()
	head := gtkui.NewBox(false, 12)
	row := pingRowW{root: root, target: newLabel("", "row-title"), state: newLabel("", "")}
	row.state.SetHExpand(true)
	row.state.SetXAlign(1)
	head.Append(row.target)
	head.Append(row.state)
	root.Append(head)
	row.detail = newLabel("", "dim")
	root.Append(row.detail)
	return row
}

func (a *app) updateRed(snap dashboard.Snapshot, now time.Time) {
	for i, f := range snap.Interfaces {
		for i >= len(a.ifaceRows) {
			row := newIfaceRow()
			a.ifaceRows = append(a.ifaceRows, row)
			a.ifaceBox.Append(row.root)
		}
		row := a.ifaceRows[i]
		row.root.SetVisible(true)
		row.name.SetText(f.Iface)
		row.detail.SetText(a.prefs.Language.ifaceDetail(f.Info))
		row.detail.SetVisible(f.Info != nil)
		row.rx.label.SetText("↓ " + a.tr("chart.legendRx"))
		row.rx.value.SetText(dashboard.FormatRate(f.RxRate))
		row.tx.label.SetText("↑ " + a.tr("chart.legendTx"))
		row.tx.value.SetText(dashboard.FormatRate(f.TxRate))
	}
	for _, row := range a.ifaceRows[len(snap.Interfaces):] {
		row.root.SetVisible(false)
	}
	a.ifaceEmpty.SetVisible(len(snap.Interfaces) == 0)

	for i, p := range snap.Ping {
		for i >= len(a.pingRows) {
			row := newPingRow()
			a.pingRows = append(a.pingRows, row)
			a.pingBox.Append(row.root)
		}
		row := a.pingRows[i]
		row.root.SetVisible(true)
		row.target.SetText(p.Target)
		if p.OK {
			row.state.SetText(a.tr("network.pingOK", a.prefs.Language.decimal(p.RTTMS)))
			setStateClass(row.state, true)
		} else {
			row.state.SetText(a.tr("network.pingFail"))
			setStateClass(row.state, false)
		}
		row.detail.SetText(a.tr("network.pingInfo",
			a.prefs.Language.decimal(p.LossPercent), a.prefs.Language.relative(now, p.At)))
	}
	for _, row := range a.pingRows[len(snap.Ping):] {
		row.root.SetVisible(false)
	}
	a.pingEmpty.SetVisible(len(snap.Ping) == 0)
	a.updateLatencyChart(a.pingChart, snap.Latency)
}

// --- Conexiones -------------------------------------------------------------

type connRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	copyBtn       *gtkui.Button
	copyTitle     string
	copyText      string
}

func (a *app) buildConnections() *gtkui.Box {
	box := a.page("connections")
	entry := a.searchEntry(a.connQuery, func(q string) {
		a.connQuery = q
		a.renderConnections()
	})
	box.Append(searchToolbar(entry))
	a.connSummary = newLabel("", "card-title")
	box.Append(a.connSummary)
	a.connBox = gtkui.NewBox(true, 10)
	box.Append(a.connBox)
	a.connEmpty = newWrapLabel(a.tr("connections.empty"), "dim")
	box.Append(a.connEmpty)
	return box
}

func (a *app) newConnRow(idx int) connRowW {
	root := card()
	row := connRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	head := gtkui.NewBox(false, 8)
	row.title.SetHExpand(true)
	head.Append(row.title)
	row.copyBtn = a.newCopyChip(
		func() string { return a.connRows[idx].copyTitle },
		func() string { return a.connRows[idx].copyText },
	)
	head.Append(row.copyBtn)
	root.Append(head)
	root.Append(row.detail)
	return row
}

// updateConnections renders the live sockets already collected off the GTK
// thread. A read failure is explained in the empty state instead of failing
// the rest of the refresh.
// newPlainConnRow builds a socket card without the copy chip, used by the
// Security page where rows are rebuilt from a separate report.
func newPlainConnRow() connRowW {
	root := card()
	row := connRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

func (a *app) updateConnections(live liveSnapshot) {
	a.conns, a.connErr = live.conns, live.connErr
	if live.connErr != nil {
		a.conns = nil
	}
	a.renderConnections()
}

// connText is one rendered socket row before it is bound to widgets.
type connText struct {
	title, detail string
}

// renderConnections applies the search query to the cached socket snapshot.
func (a *app) renderConnections() {
	if a.connSummary == nil {
		return
	}
	if a.connErr != nil {
		a.connSummary.SetText("")
		for _, row := range a.connRows {
			row.root.SetVisible(false)
		}
		a.connEmpty.SetText(a.tr("connections.error", a.connErr.Error()))
		a.connEmpty.SetVisible(true)
		return
	}
	l := a.prefs.Language
	all := make([]connText, 0, len(a.conns))
	filtered := make([]connText, 0, len(a.conns))
	for _, c := range a.conns {
		t := connText{title: l.connectionTitle(c), detail: l.connectionDetail(c)}
		all = append(all, t)
		if matchesQuery(a.connQuery, t.title, t.detail, c.Process, c.Protocol, c.State) {
			filtered = append(filtered, t)
		}
	}
	shown := len(filtered)
	if shown > maxConnectionRows {
		shown = maxConnectionRows
	}
	summary := a.tr("connections.summary", len(all))
	if strings.TrimSpace(a.connQuery) != "" {
		summary = a.filteredSummary(summary, len(filtered), len(all))
	}
	if shown < len(filtered) {
		summary = joinNonEmpty(" · ", summary, a.tr("connections.truncated", maxConnectionRows))
	}
	a.connSummary.SetText(summary)
	for i := 0; i < shown; i++ {
		for i >= len(a.connRows) {
			a.connRows = append(a.connRows, a.newConnRow(i))
			a.connBox.Append(a.connRows[i].root)
		}
		row := &a.connRows[i]
		row.root.SetVisible(true)
		row.copyTitle = filtered[i].title
		row.copyText = joinNonEmpty("\n", filtered[i].title, filtered[i].detail)
		row.title.SetText(filtered[i].title)
		row.detail.SetText(filtered[i].detail)
		row.copyBtn.SetTooltipText(a.tr("row.copyTip", filtered[i].title))
	}
	for _, row := range a.connRows[shown:] {
		row.root.SetVisible(false)
	}
	if len(all) == 0 {
		a.connEmpty.SetText(a.tr("connections.empty"))
		a.connEmpty.SetVisible(true)
	} else if shown == 0 {
		a.connEmpty.SetText(a.noMatchesText(a.connQuery))
		a.connEmpty.SetVisible(true)
	} else {
		a.connEmpty.SetVisible(false)
	}
}

// --- Procesos ---------------------------------------------------------------

type processRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	mem           *gtkui.Label
	copyBtn       *gtkui.Button
	copyTitle     string
	copyText      string
	procName      string
	procValue     float64
}

type processLegendRowW struct {
	root  *gtkui.Box
	dot   *gtkui.ColorDot
	name  *gtkui.Label
	value *gtkui.Label
}

func newProcessLegendRow() processLegendRowW {
	root := gtkui.NewBox(false, 10)
	dot := gtkui.NewColorDot("#94a3b8", 12)
	name := newLabel("", "")
	name.SetHExpand(true)
	value := newLabel("", "dim")
	value.SetXAlign(1)
	root.Append(dot)
	root.Append(name)
	root.Append(value)
	return processLegendRowW{root: root, dot: dot, name: name, value: value}
}

// buildProcesses creates the interactive usage donut chart with its metric
// selector and legend, the search and sort toolbar, and the process list.
func (a *app) buildProcesses() *gtkui.Box {
	box := a.page("processes")
	a.procChartCard = titledCard(a.tr("processes.chartTitle"))
	a.procChartCard.AddCSSClass("chart-card")
	a.procChartCard.Append(newWrapLabel(a.tr("processes.chartSub"), "dim"))

	metricLabels := make([]string, len(processMetricChoices))
	metricSelected := 0
	for i, metric := range processMetricChoices {
		metricLabels[i] = a.processMetricLabel(metric)
		if metric == a.procMetric {
			metricSelected = i
		}
	}
	metricBox, _ := segmented(metricLabels, metricSelected, func(i int) {
		a.procMetric = processMetricChoices[i]
		a.renderProcesses()
	})
	metricRow := gtkui.NewBox(false, 10)
	metricRow.Append(newLabel(a.tr("processes.metricLabel"), "dim"))
	metricRow.Append(metricBox)
	a.procChartCard.Append(metricRow)

	body := gtkui.NewBox(false, 20)
	a.procChart = gtkui.NewDonutChart(200)
	a.procChart.SetColors(donutPalette(a.theme), a.theme.Colors["text"], a.theme.Colors["border"])
	a.procChart.SetOnHover(func(idx int) { a.highlightProcessSlice(idx) })
	body.Append(a.procChart)
	a.procLegendBox = gtkui.NewBox(true, 10)
	a.procLegendBox.SetHExpand(true)
	body.Append(a.procLegendBox)
	a.procChartCard.Append(body)
	a.procChartCard.SetVisible(false)
	box.Append(a.procChartCard)

	labels := make([]string, len(processSortChoices))
	selected := 0
	for i, mode := range processSortChoices {
		switch mode {
		case processSortCPU:
			labels[i] = a.tr("processes.sortCPU")
		case processSortNet:
			labels[i] = a.tr("processes.sortNet")
		case processSortDisk:
			labels[i] = a.tr("processes.sortDisk")
		case processSortName:
			labels[i] = a.tr("processes.sortName")
		default:
			labels[i] = a.tr("processes.sortMemory")
		}
		if mode == a.procSort {
			selected = i
		}
	}
	sortBox, _ := segmented(labels, selected, func(i int) {
		a.procSort = processSortChoices[i]
		a.renderProcesses()
	})
	toolbar := searchToolbar(
		a.searchEntry(a.procQuery, func(q string) {
			a.procQuery = q
			a.renderProcesses()
		}),
		newLabel(a.tr("processes.sort"), "dim"),
		sortBox,
	)
	box.Append(toolbar)

	a.procSummary = newLabel("", "card-title")
	box.Append(a.procSummary)
	a.procBox = gtkui.NewBox(true, 10)
	box.Append(a.procBox)
	a.procEmpty = newWrapLabel(a.tr("processes.empty"), "dim")
	box.Append(a.procEmpty)
	return box
}

func (a *app) newProcessRow(idx int) processRowW {
	root := card()
	head := gtkui.NewBox(false, 10)
	title := newLabel("", "row-title")
	title.SetHExpand(true)
	mem := newLabel("", "accent")
	mem.SetXAlign(1)
	copyBtn := a.newCopyChip(
		func() string { return a.procRows[idx].copyTitle },
		func() string { return a.procRows[idx].copyText },
	)
	head.Append(title)
	head.Append(mem)
	head.Append(copyBtn)
	row := processRowW{
		root: root, title: title, mem: mem, copyBtn: copyBtn,
		detail: newWrapLabel("", "dim"),
	}
	root.Append(head)
	root.Append(row.detail)
	return row
}

// updateProcesses stores the live processes already collected off the GTK
// thread and re-renders the page with the current filter and sort order.
func (a *app) updateProcesses(live liveSnapshot) {
	if live.procErr != nil {
		a.procData, a.procErr = live.procs, live.procErr
		a.renderProcesses()
		return
	}
	now := time.Now()
	procs := live.procs
	if a.procPrevCPU != nil && !a.procPrevAt.IsZero() {
		procs = applyProcessUsage(procs, a.procPrevCPU, now.Sub(a.procPrevAt))
	}
	procs = applyProcessNetwork(procs, live.procNet)
	a.procPrevCPU = processCPUStates(live.procs)
	a.procPrevAt = now
	a.procData, a.procErr = procs, nil
	a.renderProcesses()
}

// renderProcesses redraws the process chart, legend and filtered list without
// reading /proc again, so search, sort and metric changes are instant.
func (a *app) renderProcesses() {
	if a.procSummary == nil {
		return
	}
	if a.procErr != nil {
		a.procSummary.SetText("")
		a.procChartCard.SetVisible(false)
		for _, row := range a.procRows {
			row.root.SetVisible(false)
			row.root.RemoveCSSClass("process-row-highlight")
		}
		a.procEmpty.SetText(a.tr("processes.error", a.procErr.Error()))
		a.procEmpty.SetVisible(true)
		return
	}
	l := a.prefs.Language
	procs := a.procData
	metric := a.procMetric

	slices, total := processChartData(procs, metric, maxProcessSlices)
	a.procSlices = slices
	a.procTopNames = make(map[string]bool, len(slices))
	for _, sl := range slices {
		if !sl.Other {
			a.procTopNames[sl.Name] = true
		}
	}
	a.highlightProcessSlice(-1)
	a.procChartCard.SetVisible(len(slices) > 0)
	values := make([]float64, len(slices))
	hover := make([]string, len(slices))
	donutColors := donutPalette(a.theme)
	for i, sl := range slices {
		values[i] = sl.Value
		hover[i] = l.decimal(sl.Share) + " %"
		for i >= len(a.procLegendRows) {
			row := newProcessLegendRow()
			a.procLegendRows = append(a.procLegendRows, row)
			a.procLegendBox.Append(row.root)
		}
		row := a.procLegendRows[i]
		row.root.SetVisible(true)
		row.dot.SetColor(donutColors[i%len(donutColors)])
		name := sl.Name
		if sl.Other {
			name = a.tr("processes.other")
		}
		row.name.SetText(name)
		row.value.SetText(a.tr("processes.chartValue",
			formatProcessMetric(l, metric, sl.Value), l.decimal(sl.Share)))
	}
	for _, row := range a.procLegendRows[len(slices):] {
		row.root.SetVisible(false)
		row.root.RemoveCSSClass("legend-hover")
	}
	if len(slices) > 0 {
		a.procChart.SetHoverLabels(hover)
		a.procChart.SetSlices(values, formatProcessMetric(l, metric, total))
	}

	filtered := make([]domain.Process, 0, len(procs))
	for _, p := range procs {
		title := l.processTitle(p)
		mem := dashboard.FormatBytes(p.RSSBytes)
		detail := l.processDetail(p)
		if matchesQuery(a.procQuery, title, detail, mem, p.Name) {
			filtered = append(filtered, p)
		}
	}
	sorted := sortProcesses(filtered, a.procSort)
	shown := len(sorted)
	if shown > maxProcessRows {
		shown = maxProcessRows
	}
	summary := a.tr("processes.summary", len(procs))
	if strings.TrimSpace(a.procQuery) != "" {
		summary = joinNonEmpty(" · ", summary, a.tr("list.filtered", len(filtered), len(procs)))
	}
	if shown < len(sorted) {
		summary = joinNonEmpty(" · ", summary, a.tr("processes.truncated", maxProcessRows))
	}
	a.procSummary.SetText(summary)

	for i := 0; i < shown; i++ {
		for i >= len(a.procRows) {
			idx := len(a.procRows)
			row := a.newProcessRow(idx)
			a.procRows = append(a.procRows, row)
			a.procBox.Append(row.root)
		}
		row := a.procRows[i]
		p := sorted[i]
		title := l.processTitle(p)
		mem := dashboard.FormatBytes(p.RSSBytes)
		detail := l.processDetail(p)
		row.root.SetVisible(true)
		row.root.RemoveCSSClass("process-row-highlight")
		row.title.SetText(title)
		row.mem.SetText(mem)
		row.detail.SetText(detail)
		row.procName = p.Name
		row.procValue = processMetricValue(p, metric)
		row.copyTitle = title
		row.copyText = joinNonEmpty(" · ", title, mem, detail)
		row.copyBtn.SetTooltipText(a.tr("row.copyTip", title))
	}
	for _, row := range a.procRows[shown:] {
		row.root.SetVisible(false)
		row.root.RemoveCSSClass("process-row-highlight")
		row.procName = ""
	}
	switch {
	case len(procs) == 0:
		a.procEmpty.SetText(a.tr("processes.empty"))
		a.procEmpty.SetVisible(true)
	case len(sorted) == 0:
		a.procEmpty.SetText(a.noMatchesText(a.procQuery))
		a.procEmpty.SetVisible(true)
	default:
		a.procEmpty.SetVisible(false)
	}
}

// highlightProcessSlice highlights the legend row and every visible process
// row matching the hovered donut slice. A negative index clears the highlight.
func (a *app) highlightProcessSlice(idx int) {
	for _, row := range a.procRows {
		row.root.RemoveCSSClass("process-row-highlight")
	}
	for _, row := range a.procLegendRows {
		row.root.RemoveCSSClass("legend-hover")
	}
	if idx < 0 || idx >= len(a.procSlices) || idx >= len(a.procLegendRows) {
		return
	}
	sl := a.procSlices[idx]
	a.procLegendRows[idx].root.AddCSSClass("legend-hover")
	for i := range a.procRows {
		row := &a.procRows[i]
		if row.procName == "" {
			continue
		}
		match := false
		if sl.Other {
			match = !a.procTopNames[row.procName] && row.procValue > 0
		} else {
			match = row.procName == sl.Name
		}
		if match {
			row.root.AddCSSClass("process-row-highlight")
		}
	}
}

// --- Rutas ------------------------------------------------------------------

type routeRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	copyBtn       *gtkui.Button
	copyTitle     string
	copyText      string
}

func (a *app) buildRoutes() *gtkui.Box {
	box := a.page("routes")
	entry := a.searchEntry(a.routeQuery, func(q string) {
		a.routeQuery = q
		a.renderRoutes()
	})
	box.Append(searchToolbar(entry))
	a.routeSummary = newLabel("", "card-title")
	box.Append(a.routeSummary)
	a.routeBox = gtkui.NewBox(true, 10)
	box.Append(a.routeBox)
	a.routeEmpty = newWrapLabel(a.tr("routes.empty"), "dim")
	box.Append(a.routeEmpty)
	return box
}

func (a *app) newRouteRow(idx int) routeRowW {
	root := card()
	row := routeRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	head := gtkui.NewBox(false, 8)
	row.title.SetHExpand(true)
	head.Append(row.title)
	row.copyBtn = a.newCopyChip(
		func() string { return a.routeRows[idx].copyTitle },
		func() string { return a.routeRows[idx].copyText },
	)
	head.Append(row.copyBtn)
	root.Append(head)
	root.Append(row.detail)
	return row
}

// updateRoutes stores the live IPv4/IPv6 routing tables already collected
// off the GTK thread and renders them. A read failure is explained in the
// empty state instead of failing the rest of the refresh.
func (a *app) updateRoutes(live liveSnapshot) {
	a.routeData, a.routeErr = live.routes, live.routeErr
	if live.routeErr != nil {
		a.routeData = nil
	}
	a.renderRoutes()
}

// routeText is one rendered route row before it is bound to widgets.
type routeText struct {
	title, detail string
}

// renderRoutes applies the search query to the cached routing table.
func (a *app) renderRoutes() {
	if a.routeSummary == nil {
		return
	}
	if a.routeErr != nil {
		a.routeSummary.SetText("")
		for _, row := range a.routeRows {
			row.root.SetVisible(false)
		}
		a.routeEmpty.SetText(a.tr("routes.error", a.routeErr.Error()))
		a.routeEmpty.SetVisible(true)
		return
	}
	l := a.prefs.Language
	routes := a.routeData
	all := make([]routeText, 0, len(routes))
	filtered := make([]routeText, 0, len(routes))
	for _, r := range routes {
		t := routeText{title: l.routeTitle(r), detail: l.routeDetail(r)}
		all = append(all, t)
		if matchesQuery(a.routeQuery, t.title, t.detail, r.Gateway, r.Interface) {
			filtered = append(filtered, t)
		}
	}
	shown := len(filtered)
	if shown > maxRouteRows {
		shown = maxRouteRows
	}
	v4, v6 := 0, 0
	for _, r := range routes {
		if r.Family == "IPv4" {
			v4++
		} else {
			v6++
		}
	}
	summary := a.tr("routes.summary", len(all), v4, v6)
	if strings.TrimSpace(a.routeQuery) != "" {
		summary = a.filteredSummary(summary, len(filtered), len(all))
	}
	if shown < len(filtered) {
		summary = joinNonEmpty(" · ", summary, a.tr("routes.truncated", maxRouteRows))
	}
	a.routeSummary.SetText(summary)
	for i := 0; i < shown; i++ {
		for i >= len(a.routeRows) {
			a.routeRows = append(a.routeRows, a.newRouteRow(i))
			a.routeBox.Append(a.routeRows[i].root)
		}
		row := &a.routeRows[i]
		row.root.SetVisible(true)
		row.copyTitle = filtered[i].title
		row.copyText = joinNonEmpty("\n", filtered[i].title, filtered[i].detail)
		row.title.SetText(filtered[i].title)
		row.detail.SetText(filtered[i].detail)
		row.copyBtn.SetTooltipText(a.tr("row.copyTip", filtered[i].title))
	}
	for _, row := range a.routeRows[shown:] {
		row.root.SetVisible(false)
	}
	if len(all) == 0 {
		a.routeEmpty.SetText(a.tr("routes.empty"))
		a.routeEmpty.SetVisible(true)
	} else if shown == 0 {
		a.routeEmpty.SetText(a.noMatchesText(a.routeQuery))
		a.routeEmpty.SetVisible(true)
	} else {
		a.routeEmpty.SetVisible(false)
	}
}

// --- Vecinos ----------------------------------------------------------------

type neighborRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	copyBtn       *gtkui.Button
	copyTitle     string
	copyText      string
}

func (a *app) buildNeighbors() *gtkui.Box {
	box := a.page("neighbors")
	entry := a.searchEntry(a.neighborQuery, func(q string) {
		a.neighborQuery = q
		a.renderNeighbors()
	})
	box.Append(searchToolbar(entry))
	a.neighborSummary = newLabel("", "card-title")
	box.Append(a.neighborSummary)
	a.neighborBox = gtkui.NewBox(true, 10)
	box.Append(a.neighborBox)
	a.neighborEmpty = newWrapLabel(a.tr("neighbors.empty"), "dim")
	box.Append(a.neighborEmpty)
	return box
}

func (a *app) newNeighborRow(idx int) neighborRowW {
	root := card()
	row := neighborRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	head := gtkui.NewBox(false, 8)
	row.title.SetHExpand(true)
	head.Append(row.title)
	row.copyBtn = a.newCopyChip(
		func() string { return a.neighborRows[idx].copyTitle },
		func() string { return a.neighborRows[idx].copyText },
	)
	head.Append(row.copyBtn)
	root.Append(head)
	root.Append(row.detail)
	return row
}

// updateNeighbors stores the live ARP and IPv6 neighbour cache already
// collected off the GTK thread and renders it. A read failure is explained
// in the empty state instead of failing the rest of the refresh.
func (a *app) updateNeighbors(live liveSnapshot) {
	a.neighborData, a.neighborErr = live.neighbors, live.neighborErr
	if live.neighborErr != nil {
		a.neighborData = nil
	}
	a.renderNeighbors()
}

// neighborText is one rendered neighbour row before it is bound to widgets.
type neighborText struct {
	title, detail string
}

// renderNeighbors applies the search query to the cached neighbour table.
func (a *app) renderNeighbors() {
	if a.neighborSummary == nil {
		return
	}
	if a.neighborErr != nil {
		a.neighborSummary.SetText("")
		for _, row := range a.neighborRows {
			row.root.SetVisible(false)
		}
		a.neighborEmpty.SetText(a.tr("neighbors.error", a.neighborErr.Error()))
		a.neighborEmpty.SetVisible(true)
		return
	}
	l := a.prefs.Language
	neighbors := a.neighborData
	all := make([]neighborText, 0, len(neighbors))
	filtered := make([]neighborText, 0, len(neighbors))
	for _, n := range neighbors {
		t := neighborText{title: l.neighborTitle(n), detail: l.neighborDetail(n)}
		all = append(all, t)
		if matchesQuery(a.neighborQuery, t.title, t.detail, n.IP, n.MAC, n.Interface) {
			filtered = append(filtered, t)
		}
	}
	shown := len(filtered)
	if shown > maxNeighborRows {
		shown = maxNeighborRows
	}
	v4, v6 := 0, 0
	for _, n := range neighbors {
		if n.Family == "IPv4" {
			v4++
		} else {
			v6++
		}
	}
	summary := a.tr("neighbors.summary", len(all), v4, v6)
	if strings.TrimSpace(a.neighborQuery) != "" {
		summary = a.filteredSummary(summary, len(filtered), len(all))
	}
	if shown < len(filtered) {
		summary = joinNonEmpty(" · ", summary, a.tr("neighbors.truncated", maxNeighborRows))
	}
	a.neighborSummary.SetText(summary)
	for i := 0; i < shown; i++ {
		for i >= len(a.neighborRows) {
			a.neighborRows = append(a.neighborRows, a.newNeighborRow(i))
			a.neighborBox.Append(a.neighborRows[i].root)
		}
		row := &a.neighborRows[i]
		row.root.SetVisible(true)
		row.copyTitle = filtered[i].title
		row.copyText = joinNonEmpty("\n", filtered[i].title, filtered[i].detail)
		row.title.SetText(filtered[i].title)
		row.detail.SetText(filtered[i].detail)
		row.copyBtn.SetTooltipText(a.tr("row.copyTip", filtered[i].title))
	}
	for _, row := range a.neighborRows[shown:] {
		row.root.SetVisible(false)
	}
	if len(all) == 0 {
		a.neighborEmpty.SetText(a.tr("neighbors.empty"))
		a.neighborEmpty.SetVisible(true)
	} else if shown == 0 {
		a.neighborEmpty.SetText(a.noMatchesText(a.neighborQuery))
		a.neighborEmpty.SetVisible(true)
	} else {
		a.neighborEmpty.SetVisible(false)
	}
}

// --- Dispositivos -----------------------------------------------------------

type deviceRowW struct {
	root                *gtkui.Box
	title, meta, detail *gtkui.Label
	copyBtn             *gtkui.Button
	data                dashboard.DeviceRow
	iface               string
	now                 time.Time
}

func (a *app) buildDevices() *gtkui.Box {
	box := a.page("devices")
	a.devNote = newWrapLabel(a.tr("devices.hint"), "dim")
	box.Append(a.devNote)
	entry := a.searchEntry(a.devQuery, func(q string) {
		a.devQuery = q
		a.renderDevices()
	})
	box.Append(searchToolbar(entry))
	a.devBox = gtkui.NewBox(true, 10)
	box.Append(a.devBox)
	a.devEmpty = newWrapLabel(a.tr("devices.empty"), "dim")
	box.Append(a.devEmpty)
	return box
}

func (a *app) newDeviceRow() *deviceRowW {
	root := card()
	row := &deviceRowW{
		root:   root,
		title:  newLabel("", "row-title"),
		meta:   newWrapLabel("", "dim"),
		detail: newWrapLabel("", "dim"),
	}
	row.title.SetWrap(true)
	row.title.SetHExpand(true)
	head := gtkui.NewBox(false, 8)
	head.Append(row.title)
	row.copyBtn = gtkui.NewButton()
	row.copyBtn.AddCSSClass("copy-chip")
	content := gtkui.NewBox(false, 6)
	content.Append(gtkui.NewImageFromIconName("edit-copy-symbolic"))
	content.Append(newLabel(a.tr("devices.copy"), ""))
	row.copyBtn.SetChild(content)
	row.copyBtn.ConnectClicked(func() { a.copyDevice(row) })
	head.Append(row.copyBtn)
	root.Append(head)
	root.Append(row.meta)
	root.Append(row.detail)
	return row
}

func (a *app) updateDevices(snap dashboard.Snapshot, now time.Time) {
	a.devSnapshot = snap
	a.devNow = now
	a.renderDevices()
}

// deviceText is one rendered device row before it is bound to widgets.
type deviceText struct {
	data               dashboard.DeviceRow
	iface, title, meta string
	detail             string
}

// renderDevices applies the search query to the cached device snapshot.
func (a *app) renderDevices() {
	if a.devBox == nil {
		return
	}
	l := a.prefs.Language
	rows := make([]deviceText, 0, len(a.devSnapshot.Devices))
	for _, d := range a.devSnapshot.Devices {
		iface := d.Iface
		if iface == "" {
			iface = ifaceForIP(d.IP, a.devSnapshot.Interfaces)
		}
		title := l.deviceTitle(d)
		meta := l.deviceMeta(d)
		detail := l.deviceDetail(d, iface, a.devNow)
		if matchesQuery(a.devQuery, title, meta, detail, d.IP, d.MAC, iface) {
			rows = append(rows, deviceText{data: d, iface: iface, title: title, meta: meta, detail: detail})
		}
	}
	for i, rt := range rows {
		for i >= len(a.devRows) {
			row := a.newDeviceRow()
			a.devRows = append(a.devRows, row)
			a.devBox.Append(row.root)
		}
		row := a.devRows[i]
		row.data, row.iface, row.now = rt.data, rt.iface, a.devNow
		row.root.SetVisible(true)
		row.title.SetText(rt.title)
		row.meta.SetText(rt.meta)
		row.meta.SetVisible(rt.meta != "")
		row.detail.SetText(rt.detail)
		row.copyBtn.SetTooltipText(a.tr("devices.copyTooltip", rt.title))
	}
	for _, row := range a.devRows[len(rows):] {
		row.root.SetVisible(false)
	}
	if len(a.devSnapshot.Devices) == 0 {
		a.devEmpty.SetText(a.tr("devices.empty"))
		a.devEmpty.SetVisible(true)
	} else if len(rows) == 0 {
		a.devEmpty.SetText(a.noMatchesText(a.devQuery))
		a.devEmpty.SetVisible(true)
	} else {
		a.devEmpty.SetVisible(false)
	}
}

// copyDevice copies the full data of one device card to the clipboard.
func (a *app) copyDevice(row *deviceRowW) {
	title := a.prefs.Language.deviceTitle(row.data)
	a.win.CopyText(a.prefs.Language.deviceSummary(row.data, row.iface, row.now))
	if a.devNote != nil {
		a.devNote.SetText(a.tr("devices.copied", title))
	}
}

// --- Traffic -----------------------------------------------------------------

func (a *app) buildUso() *gtkui.Box {
	box := a.page("traffic")
	a.usoChart = a.addTrafficChart(box, "chart.trafficTitle", "chart.trafficSub")
	cards := cardRow()
	a.usoDayRx, a.usoDayTx = addUsagePair(cards, a.tr("usage.today"))
	a.usoMonthRx, a.usoMonthTx = addUsagePair(cards, a.tr("usage.month"))
	a.usoProjRx, a.usoProjTx = addUsagePair(cards, a.tr("usage.projection"))
	box.Append(cards)
	box.Append(newWrapLabel(a.tr("usage.note"), "dim"))
	return box
}

func addUsagePair(box *gtkui.Box, title string) (valueRow, valueRow) {
	block := titledCard(title)
	rx := newValueRow("rx")
	block.Append(rx.box())
	tx := newValueRow("tx")
	block.Append(tx.box())
	box.Append(block)
	return rx, tx
}

func (a *app) updateUso(snap dashboard.Snapshot) {
	a.updateTrafficChart(a.usoChart, snap.Traffic)
	u := snap.Usage
	set := func(label string, r valueRow, bytes uint64) {
		r.label.SetText(label)
		r.value.SetText(dashboard.FormatBytes(bytes))
	}
	set("↓ "+a.tr("chart.legendRx"), a.usoDayRx, u.DayRxBytes)
	set("↑ "+a.tr("chart.legendTx"), a.usoDayTx, u.DayTxBytes)
	set("↓ "+a.tr("chart.legendRx"), a.usoMonthRx, u.MonthRxBytes)
	set("↑ "+a.tr("chart.legendTx"), a.usoMonthTx, u.MonthTxBytes)
	set("↓ "+a.tr("chart.legendRx"), a.usoProjRx, u.ProjRxBytes)
	set("↑ "+a.tr("chart.legendTx"), a.usoProjTx, u.ProjTxBytes)
}

// --- Eventos ----------------------------------------------------------------

type eventRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	labels        *gtkui.Label
	copyBtn       *gtkui.Button
	copyTitle     string
	copyText      string
}

func (a *app) buildEventos() *gtkui.Box {
	box := a.page("events")
	entry := a.searchEntry(a.evQuery, func(q string) {
		a.evQuery = q
		a.renderEventos()
	})
	box.Append(searchToolbar(entry))
	a.evSummary = newLabel("", "card-title")
	box.Append(a.evSummary)
	a.evBox = gtkui.NewBox(true, 10)
	box.Append(a.evBox)
	a.evEmpty = newWrapLabel(a.tr("events.empty"), "dim")
	box.Append(a.evEmpty)
	return box
}

func (a *app) newEventRow(idx int) eventRowW {
	root := card()
	row := eventRowW{
		root: root, title: newLabel("", "row-title"),
		detail: newWrapLabel("", ""), labels: newWrapLabel("", "dim"),
	}
	head := gtkui.NewBox(false, 8)
	row.title.SetHExpand(true)
	head.Append(row.title)
	row.copyBtn = a.newCopyChip(
		func() string { return a.evRows[idx].copyTitle },
		func() string { return a.evRows[idx].copyText },
	)
	head.Append(row.copyBtn)
	root.Append(head)
	root.Append(row.detail)
	root.Append(row.labels)
	return row
}

// setSeverityClass marks an event card so its edge shows the severity.
func setSeverityClass(w *gtkui.Box, severity string) {
	for sev := range severityTitles {
		w.RemoveCSSClass("sev-" + sev)
	}
	if _, ok := severityTitles[severity]; ok {
		w.AddCSSClass("sev-" + severity)
	}
}

func (a *app) updateEventos(snap dashboard.Snapshot) {
	a.evData = append([]dashboard.EventRow(nil), snap.Events...)
	a.evOpen, a.ev24h = snap.EventsOpen, snap.Events24h
	a.renderEventos()
}

// eventText is one rendered event row before it is bound to widgets.
type eventText struct {
	event                 dashboard.EventRow
	title, detail, labels string
}

// renderEventos applies the search query to the cached event list.
func (a *app) renderEventos() {
	if a.evSummary == nil {
		return
	}
	l := a.prefs.Language
	all := make([]eventText, 0, len(a.evData))
	filtered := make([]eventText, 0, len(a.evData))
	for _, ev := range a.evData {
		state := a.tr("events.closed")
		if ev.Open {
			state = a.tr("events.open")
		}
		title := l.eventTitle(ev.Type)
		detail := joinNonEmpty(" · ", l.severityTitle(ev.Severity), state,
			a.tr("events.since", l.dateTime(ev.StartedAt)), a.tr("events.duration", ev.Duration))
		t := eventText{event: ev, title: title, detail: detail, labels: ev.Labels}
		all = append(all, t)
		if matchesQuery(a.evQuery, title, detail, ev.Labels, ev.Severity, ev.Type) {
			filtered = append(filtered, t)
		}
	}
	summary := a.tr("events.summary", a.evOpen, a.ev24h)
	if strings.TrimSpace(a.evQuery) != "" {
		summary = a.filteredSummary(summary, len(filtered), len(all))
	}
	a.evSummary.SetText(summary)
	for i := 0; i < len(filtered); i++ {
		for i >= len(a.evRows) {
			a.evRows = append(a.evRows, a.newEventRow(i))
			a.evBox.Append(a.evRows[i].root)
		}
		row := &a.evRows[i]
		row.root.SetVisible(true)
		setSeverityClass(row.root, filtered[i].event.Severity)
		row.copyTitle = filtered[i].title
		row.copyText = joinNonEmpty("\n", filtered[i].title, filtered[i].detail, filtered[i].labels)
		row.title.SetText(filtered[i].title)
		row.detail.SetText(filtered[i].detail)
		row.labels.SetText(filtered[i].labels)
		row.labels.SetVisible(filtered[i].labels != "")
		row.copyBtn.SetTooltipText(a.tr("row.copyTip", filtered[i].title))
	}
	for _, row := range a.evRows[len(filtered):] {
		row.root.SetVisible(false)
	}
	if len(all) == 0 {
		a.evEmpty.SetText(a.tr("events.empty"))
		a.evEmpty.SetVisible(true)
	} else if len(filtered) == 0 {
		a.evEmpty.SetText(a.noMatchesText(a.evQuery))
		a.evEmpty.SetVisible(true)
	} else {
		a.evEmpty.SetVisible(false)
	}
}
