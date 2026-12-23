// modules/app/sections.go
// The monitoring pages (overview, network, connections, processes, routes, neighbors, devices, traffic) and refresh.
// Used by window.go; depends on text.go, i18n.go, modules/dashboard and the minimal GTK binding (gtkui).
package main

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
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

// newChart creates a chart wired to the current light or dark palette.
func (a *app) newChart(height int) *gtkui.Chart {
	chart := gtkui.NewChart(height, true)
	first, second, grid := chartPalette(a.theme)
	chart.SetColors(first, second, grid)
	a.charts = append(a.charts, chart)
	return chart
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
	chart := a.newChart(220)
	chart.SetVisible(false)
	right.Append(chart)
	empty := newWrapLabel(a.tr("chart.empty"), "dim")
	right.Append(empty)
	meta := newWrapLabel("", "dim")
	right.Append(meta)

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
	var max, peakRx, peakTx float64
	for i, p := range history {
		rx[i], tx[i] = p.RxRate, p.TxRate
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
	c.chart.SetSeries(rx, tx, max)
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
	chart := a.newChart(180)
	chart.SetVisible(false)
	right.Append(chart)
	empty := newWrapLabel(a.tr("chart.empty"), "dim")
	right.Append(empty)
	meta := newWrapLabel("", "dim")
	right.Append(meta)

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
	max := 0.0
	for i, p := range history {
		values[i] = p.RTTMS
		if p.RTTMS > max {
			max = p.RTTMS
		}
	}
	c.chart.SetSeries(values, nil, max)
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

	ips := titledCard(a.tr("overview.ips"))
	a.ipFlow = gtkui.NewFlowBox()
	ips.Append(a.ipFlow)
	a.ipEmpty = newWrapLabel(a.tr("overview.ipsEmpty"), "dim")
	ips.Append(a.ipEmpty)
	a.copyNote = newWrapLabel(a.tr("overview.ipsHint"), "dim")
	ips.Append(a.copyNote)
	box.Append(ips)

	a.resChart = a.addTrafficChart(box, "chart.trafficTitle", "chart.trafficSub")

	stats := cardRow()
	a.resIfaces = a.addStat(stats, a.tr("overview.interfaces"), "network-wired-symbolic")
	a.resDevices = a.addStat(stats, a.tr("overview.devices"), "computer-symbolic")
	a.resEvents = a.addStat(stats, a.tr("overview.events"), "dialog-warning-symbolic")
	box.Append(stats)

	today := cardRow()
	a.resDayRx = a.addStat(today, "↓ "+a.tr("overview.dayRx"), "go-down-symbolic")
	a.resDayTx = a.addStat(today, "↑ "+a.tr("overview.dayTx"), "go-up-symbolic")
	box.Append(today)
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

	box.Append(newLabel(a.tr("network.ping"), "section-title"))
	a.pingBox = gtkui.NewBox(true, 10)
	box.Append(a.pingBox)
	a.pingEmpty = newWrapLabel(a.tr("network.pingEmpty"), "dim")
	box.Append(a.pingEmpty)

	a.pingChart = a.addLatencyChart(box)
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
}

func (a *app) buildConnections() *gtkui.Box {
	box := a.page("connections")
	a.connSummary = newLabel("", "card-title")
	box.Append(a.connSummary)
	a.connBox = gtkui.NewBox(true, 10)
	box.Append(a.connBox)
	a.connEmpty = newWrapLabel(a.tr("connections.empty"), "dim")
	box.Append(a.connEmpty)
	return box
}

func newConnRow() connRowW {
	root := card()
	row := connRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

// updateConnections renders the live sockets already collected off the GTK
// thread. A read failure is explained in the empty state instead of failing
// the rest of the refresh.
func (a *app) updateConnections(live liveSnapshot) {
	conns, err := live.conns, live.connErr
	if err != nil {
		a.conns = nil
		a.connErr = err
		a.connSummary.SetText("")
		for _, row := range a.connRows {
			row.root.SetVisible(false)
		}
		a.connEmpty.SetText(a.tr("connections.error", err.Error()))
		a.connEmpty.SetVisible(true)
		return
	}
	a.conns = conns
	a.connErr = nil
	l := a.prefs.Language
	shown := len(conns)
	if shown > maxConnectionRows {
		shown = maxConnectionRows
	}
	summary := a.tr("connections.summary", len(conns))
	if shown < len(conns) {
		summary = joinNonEmpty(" · ", summary, a.tr("connections.truncated", maxConnectionRows))
	}
	a.connSummary.SetText(summary)
	for i := 0; i < shown; i++ {
		for i >= len(a.connRows) {
			row := newConnRow()
			a.connRows = append(a.connRows, row)
			a.connBox.Append(row.root)
		}
		row := a.connRows[i]
		row.root.SetVisible(true)
		row.title.SetText(l.connectionTitle(conns[i]))
		row.detail.SetText(l.connectionDetail(conns[i]))
	}
	for _, row := range a.connRows[shown:] {
		row.root.SetVisible(false)
	}
	a.connEmpty.SetText(a.tr("connections.empty"))
	a.connEmpty.SetVisible(len(conns) == 0)
}

// --- Procesos ---------------------------------------------------------------

type processRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	mem           *gtkui.Label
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

// buildProcesses creates the memory donut chart with its legend, followed by
// the detailed list of processes.
func (a *app) buildProcesses() *gtkui.Box {
	box := a.page("processes")
	a.procChartCard = titledCard(a.tr("processes.chartTitle"))
	a.procChartCard.AddCSSClass("chart-card")
	a.procChartCard.Append(newWrapLabel(a.tr("processes.chartSub"), "dim"))
	body := gtkui.NewBox(false, 20)
	a.procChart = gtkui.NewDonutChart(200)
	a.procChart.SetColors(donutPalette(a.theme), a.theme.Colors["text"], a.theme.Colors["border"])
	body.Append(a.procChart)
	a.procLegendBox = gtkui.NewBox(true, 10)
	a.procLegendBox.SetHExpand(true)
	body.Append(a.procLegendBox)
	a.procChartCard.Append(body)
	a.procChartCard.SetVisible(false)
	box.Append(a.procChartCard)

	a.procSummary = newLabel("", "card-title")
	box.Append(a.procSummary)
	a.procBox = gtkui.NewBox(true, 10)
	box.Append(a.procBox)
	a.procEmpty = newWrapLabel(a.tr("processes.empty"), "dim")
	box.Append(a.procEmpty)
	return box
}

func newProcessRow() processRowW {
	root := card()
	head := gtkui.NewBox(false, 12)
	title := newLabel("", "row-title")
	title.SetHExpand(true)
	mem := newLabel("", "accent")
	mem.SetXAlign(1)
	head.Append(title)
	head.Append(mem)
	row := processRowW{
		root: root, title: title, mem: mem,
		detail: newWrapLabel("", "dim"),
	}
	root.Append(head)
	root.Append(row.detail)
	return row
}

// updateProcesses renders the live processes already collected off the GTK
// thread. A read failure is explained in the empty state instead of failing
// the rest of the refresh.
func (a *app) updateProcesses(live liveSnapshot) {
	procs, err := live.procs, live.procErr
	if err != nil {
		a.procSummary.SetText("")
		a.procChartCard.SetVisible(false)
		for _, row := range a.procRows {
			row.root.SetVisible(false)
		}
		a.procEmpty.SetText(a.tr("processes.error", err.Error()))
		a.procEmpty.SetVisible(true)
		return
	}
	l := a.prefs.Language
	shown := len(procs)
	if shown > maxProcessRows {
		shown = maxProcessRows
	}
	summary := a.tr("processes.summary", len(procs))
	if shown < len(procs) {
		summary = joinNonEmpty(" · ", summary, a.tr("processes.truncated", maxProcessRows))
	}
	a.procSummary.SetText(summary)

	slices, total := processChartData(procs, maxProcessSlices)
	a.procChartCard.SetVisible(len(slices) > 0)
	values := make([]float64, len(slices))
	donutColors := donutPalette(a.theme)
	for i, sl := range slices {
		values[i] = float64(sl.RSS)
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
			dashboard.FormatBytes(sl.RSS), l.decimal(sl.Share)))
	}
	for _, row := range a.procLegendRows[len(slices):] {
		row.root.SetVisible(false)
	}
	if len(slices) > 0 {
		a.procChart.SetSlices(values, dashboard.FormatBytes(total))
	}

	for i := 0; i < shown; i++ {
		for i >= len(a.procRows) {
			row := newProcessRow()
			a.procRows = append(a.procRows, row)
			a.procBox.Append(row.root)
		}
		row := a.procRows[i]
		row.root.SetVisible(true)
		row.title.SetText(l.processTitle(procs[i]))
		row.mem.SetText(dashboard.FormatBytes(procs[i].RSSBytes))
		row.detail.SetText(l.processDetail(procs[i]))
	}
	for _, row := range a.procRows[shown:] {
		row.root.SetVisible(false)
	}
	a.procEmpty.SetText(a.tr("processes.empty"))
	a.procEmpty.SetVisible(len(procs) == 0)
}

// --- Rutas ------------------------------------------------------------------

type routeRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
}

func (a *app) buildRoutes() *gtkui.Box {
	box := a.page("routes")
	a.routeSummary = newLabel("", "card-title")
	box.Append(a.routeSummary)
	a.routeBox = gtkui.NewBox(true, 10)
	box.Append(a.routeBox)
	a.routeEmpty = newWrapLabel(a.tr("routes.empty"), "dim")
	box.Append(a.routeEmpty)
	return box
}

func newRouteRow() routeRowW {
	root := card()
	row := routeRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

// updateRoutes renders the live IPv4/IPv6 routing tables already collected
// off the GTK thread. A read failure is explained in the empty state instead
// of failing the rest of the refresh.
func (a *app) updateRoutes(live liveSnapshot) {
	routes, err := live.routes, live.routeErr
	if err != nil {
		a.routeSummary.SetText("")
		for _, row := range a.routeRows {
			row.root.SetVisible(false)
		}
		a.routeEmpty.SetText(a.tr("routes.error", err.Error()))
		a.routeEmpty.SetVisible(true)
		return
	}
	l := a.prefs.Language
	shown := len(routes)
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
	summary := a.tr("routes.summary", len(routes), v4, v6)
	if shown < len(routes) {
		summary = joinNonEmpty(" · ", summary, a.tr("routes.truncated", maxRouteRows))
	}
	a.routeSummary.SetText(summary)
	for i := 0; i < shown; i++ {
		for i >= len(a.routeRows) {
			row := newRouteRow()
			a.routeRows = append(a.routeRows, row)
			a.routeBox.Append(row.root)
		}
		row := a.routeRows[i]
		row.root.SetVisible(true)
		row.title.SetText(l.routeTitle(routes[i]))
		row.detail.SetText(l.routeDetail(routes[i]))
	}
	for _, row := range a.routeRows[shown:] {
		row.root.SetVisible(false)
	}
	a.routeEmpty.SetText(a.tr("routes.empty"))
	a.routeEmpty.SetVisible(len(routes) == 0)
}

// --- Vecinos ----------------------------------------------------------------

type neighborRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
}

func (a *app) buildNeighbors() *gtkui.Box {
	box := a.page("neighbors")
	a.neighborSummary = newLabel("", "card-title")
	box.Append(a.neighborSummary)
	a.neighborBox = gtkui.NewBox(true, 10)
	box.Append(a.neighborBox)
	a.neighborEmpty = newWrapLabel(a.tr("neighbors.empty"), "dim")
	box.Append(a.neighborEmpty)
	return box
}

func newNeighborRow() neighborRowW {
	root := card()
	row := neighborRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

// updateNeighbors renders the live ARP and IPv6 neighbour cache already
// collected off the GTK thread. A read failure is explained in the empty
// state instead of failing the rest of the refresh.
func (a *app) updateNeighbors(live liveSnapshot) {
	neighbors, err := live.neighbors, live.neighborErr
	if err != nil {
		a.neighborSummary.SetText("")
		for _, row := range a.neighborRows {
			row.root.SetVisible(false)
		}
		a.neighborEmpty.SetText(a.tr("neighbors.error", err.Error()))
		a.neighborEmpty.SetVisible(true)
		return
	}
	l := a.prefs.Language
	shown := len(neighbors)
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
	summary := a.tr("neighbors.summary", len(neighbors), v4, v6)
	if shown < len(neighbors) {
		summary = joinNonEmpty(" · ", summary, a.tr("neighbors.truncated", maxNeighborRows))
	}
	a.neighborSummary.SetText(summary)
	for i := 0; i < shown; i++ {
		for i >= len(a.neighborRows) {
			row := newNeighborRow()
			a.neighborRows = append(a.neighborRows, row)
			a.neighborBox.Append(row.root)
		}
		row := a.neighborRows[i]
		row.root.SetVisible(true)
		row.title.SetText(l.neighborTitle(neighbors[i]))
		row.detail.SetText(l.neighborDetail(neighbors[i]))
	}
	for _, row := range a.neighborRows[shown:] {
		row.root.SetVisible(false)
	}
	a.neighborEmpty.SetText(a.tr("neighbors.empty"))
	a.neighborEmpty.SetVisible(len(neighbors) == 0)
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
	for i, d := range snap.Devices {
		for i >= len(a.devRows) {
			row := a.newDeviceRow()
			a.devRows = append(a.devRows, row)
			a.devBox.Append(row.root)
		}
		row := a.devRows[i]
		iface := d.Iface
		if iface == "" {
			iface = ifaceForIP(d.IP, snap.Interfaces)
		}
		title := a.prefs.Language.deviceTitle(d)
		row.data, row.iface, row.now = d, iface, now
		row.root.SetVisible(true)
		row.title.SetText(title)
		meta := a.prefs.Language.deviceMeta(d)
		row.meta.SetText(meta)
		row.meta.SetVisible(meta != "")
		row.detail.SetText(a.prefs.Language.deviceDetail(d, iface, now))
		row.copyBtn.SetTooltipText(a.tr("devices.copyTooltip", title))
	}
	for _, row := range a.devRows[len(snap.Devices):] {
		row.root.SetVisible(false)
	}
	a.devEmpty.SetVisible(len(snap.Devices) == 0)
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
	a.usoDayRx, a.usoDayTx = addUsagePair(box, a.tr("usage.today"))
	a.usoMonthRx, a.usoMonthTx = addUsagePair(box, a.tr("usage.month"))
	a.usoProjRx, a.usoProjTx = addUsagePair(box, a.tr("usage.projection"))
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
}

func (a *app) buildEventos() *gtkui.Box {
	box := a.page("events")
	a.evSummary = newLabel("", "card-title")
	box.Append(a.evSummary)
	a.evBox = gtkui.NewBox(true, 10)
	box.Append(a.evBox)
	a.evEmpty = newWrapLabel(a.tr("events.empty"), "dim")
	box.Append(a.evEmpty)
	return box
}

func newEventRow() eventRowW {
	root := card()
	row := eventRowW{
		root: root, title: newLabel("", "row-title"),
		detail: newWrapLabel("", ""), labels: newWrapLabel("", "dim"),
	}
	root.Append(row.title)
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
	l := a.prefs.Language
	a.evSummary.SetText(a.tr("events.summary", snap.EventsOpen, snap.Events24h))
	for i, ev := range snap.Events {
		for i >= len(a.evRows) {
			row := newEventRow()
			a.evRows = append(a.evRows, row)
			a.evBox.Append(row.root)
		}
		row := a.evRows[i]
		row.root.SetVisible(true)
		setSeverityClass(row.root, ev.Severity)
		row.title.SetText(l.eventTitle(ev.Type))
		state := a.tr("events.closed")
		if ev.Open {
			state = a.tr("events.open")
		}
		row.detail.SetText(joinNonEmpty(" · ", l.severityTitle(ev.Severity), state,
			a.tr("events.since", l.dateTime(ev.StartedAt)), a.tr("events.duration", ev.Duration)))
		row.labels.SetText(ev.Labels)
		row.labels.SetVisible(ev.Labels != "")
	}
	for _, row := range a.evRows[len(snap.Events):] {
		row.root.SetVisible(false)
	}
	a.evEmpty.SetVisible(len(snap.Events) == 0)
}
