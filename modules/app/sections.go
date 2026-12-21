// modules/app/sections.go
// The window sections (Resumen, Red, Dispositivos, Uso, Eventos) and their refresh.
// Used by window.go; depends on modules/dashboard and the minimal GTK binding (gtkui).
package main

import (
	"fmt"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
)

// --- small widget helpers ---------------------------------------------------

// newLabel builds a left-aligned label, optionally with a CSS class.
func newLabel(text, class string) *gtkui.Label {
	l := gtkui.NewLabel(text)
	l.SetXAlign(0)
	if class != "" {
		l.AddCSSClass(class)
	}
	return l
}

// pageBox is the padded vertical container of a section page.
func pageBox() *gtkui.Box {
	box := gtkui.NewBox(true, 16)
	box.SetMarginTop(20)
	box.SetMarginBottom(20)
	box.SetMarginStart(20)
	box.SetMarginEnd(20)
	box.SetHExpand(true)
	return box
}

// scrolledPage wraps a section container in its own scrolling page.
func scrolledPage(child *gtkui.Box) *gtkui.ScrolledWindow {
	sw := gtkui.NewScrolledWindow()
	sw.SetChild(child)
	return sw
}

// rateRow is a "label + bar" pair used for rates and usage amounts.
type rateRow struct {
	label *gtkui.Label
	bar   *gtkui.ProgressBar
}

func newRateRow() rateRow {
	label := newLabel("", "")
	bar := gtkui.NewProgressBar()
	bar.SetShowText(false)
	bar.SetHExpand(true)
	return rateRow{label: label, bar: bar}
}

func (r rateRow) box() *gtkui.Box {
	box := gtkui.NewBox(false, 12)
	box.Append(r.label)
	box.Append(r.bar)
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

// barFraction returns v scaled to max, clamped to [0,1] (0 when max is 0).
func barFraction(v, max float64) float64 {
	if max <= 0 || v <= 0 {
		return 0
	}
	f := v / max
	if f > 1 {
		return 1
	}
	return f
}

// --- Resumen ----------------------------------------------------------------

func (a *app) buildResumen() *gtkui.Box {
	box := pageBox()
	a.resState = newLabel("Cargando…", "title-big")
	a.resUpdated = newLabel("", "dim")
	a.resGeo = newLabel("", "")
	a.resError = newLabel("", "bad")
	a.resError.SetWrap(true)
	a.resError.SetVisible(false)
	box.Append(a.resState)
	box.Append(a.resUpdated)
	box.Append(a.resGeo)
	box.Append(a.resError)

	stats := gtkui.NewBox(false, 32)
	a.resIfaces = a.addStat(stats, "Interfaces")
	a.resDevices = a.addStat(stats, "Dispositivos conectados")
	a.resEvents = a.addStat(stats, "Eventos abiertos")
	box.Append(stats)

	today := gtkui.NewBox(false, 32)
	a.resDayRx = a.addStat(today, "Descargado hoy")
	a.resDayTx = a.addStat(today, "Subido hoy")
	box.Append(today)
	return box
}

func (a *app) addStat(parent *gtkui.Box, title string) *gtkui.Label {
	col := gtkui.NewBox(true, 2)
	col.Append(newLabel(title, "dim"))
	value := newLabel("—", "stat-value")
	col.Append(value)
	parent.Append(col)
	return value
}

func (a *app) updateResumen(snap dashboard.Snapshot, now time.Time) {
	if snap.Stale {
		a.resState.SetText("Sin datos recientes")
		setStateClass(a.resState, false)
	} else {
		a.resState.SetText("En vivo")
		setStateClass(a.resState, true)
	}
	if snap.LastMetricAt != nil {
		t := *snap.LastMetricAt
		a.resUpdated.SetText(fmt.Sprintf("Última medición: %s (%s)", relativeES(now, t), dateTimeES(t)))
	} else {
		a.resUpdated.SetText("Todavía no hay mediciones.")
	}
	if snap.Geo != "" {
		a.resGeo.SetText("Ubicación: " + snap.Geo)
		a.resGeo.SetVisible(true)
	} else {
		a.resGeo.SetVisible(false)
	}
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
	rx, tx rateRow
}

type pingRowW struct {
	root           *gtkui.Box
	target, detail *gtkui.Label
	state          *gtkui.Label
}

// buildRedInto appends the interfaces and ping blocks to box (the Network
// tab page, shared with the devices block).
func (a *app) buildRedInto(box *gtkui.Box) {
	box.Append(newLabel("Interfaces de red", "section-title"))
	a.ifaceBox = gtkui.NewBox(true, 14)
	box.Append(a.ifaceBox)
	a.ifaceEmpty = newLabel("Todavía no hay datos de red. Las interfaces aparecerán aquí cuando sentineld las mida.", "dim")
	a.ifaceEmpty.SetWrap(true)
	box.Append(a.ifaceEmpty)

	box.Append(newLabel("Conexión a internet (ping)", "section-title"))
	a.pingBox = gtkui.NewBox(true, 14)
	box.Append(a.pingBox)
	a.pingEmpty = newLabel("Todavía no hay comprobaciones de conexión.", "dim")
	a.pingEmpty.SetWrap(true)
	box.Append(a.pingEmpty)
}

func newIfaceRow() ifaceRowW {
	root := gtkui.NewBox(true, 4)
	rx, tx := newRateRow(), newRateRow()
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
	root := gtkui.NewBox(true, 4)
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
	maxRx, maxTx := 0.0, 0.0
	for _, f := range snap.Interfaces {
		if f.RxRate > maxRx {
			maxRx = f.RxRate
		}
		if f.TxRate > maxTx {
			maxTx = f.TxRate
		}
	}
	for i, f := range snap.Interfaces {
		for i >= len(a.ifaceRows) {
			row := newIfaceRow()
			a.ifaceRows = append(a.ifaceRows, row)
			a.ifaceBox.Append(row.root)
		}
		row := a.ifaceRows[i]
		row.root.SetVisible(true)
		row.name.SetText(f.Iface)
		row.detail.SetText(ifaceDetailES(f.Info))
		row.detail.SetVisible(f.Info != nil)
		row.rx.label.SetText("↓ " + dashboard.FormatRate(f.RxRate))
		row.tx.label.SetText("↑ " + dashboard.FormatRate(f.TxRate))
		row.rx.bar.SetFraction(barFraction(f.RxRate, maxRx))
		row.tx.bar.SetFraction(barFraction(f.TxRate, maxTx))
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
			row.state.SetText("Funciona · " + decimalES(p.RTTMS) + " ms")
			setStateClass(row.state, true)
		} else {
			row.state.SetText("Sin respuesta")
			setStateClass(row.state, false)
		}
		row.detail.SetText(fmt.Sprintf("Pérdida %s%% · comprobado %s", decimalES(p.LossPercent), relativeES(now, p.At)))
	}
	for _, row := range a.pingRows[len(snap.Ping):] {
		row.root.SetVisible(false)
	}
	a.pingEmpty.SetVisible(len(snap.Ping) == 0)
}

// --- Dispositivos -----------------------------------------------------------

type deviceRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
}

// buildDevicesInto appends the LAN devices block to box (the Network tab page).
func (a *app) buildDevicesInto(box *gtkui.Box) {
	box.Append(newLabel("Dispositivos en la red local", "section-title"))
	a.devBox = gtkui.NewBox(true, 14)
	box.Append(a.devBox)
	a.devEmpty = newLabel("No se han detectado dispositivos. Aparecerán aquí cuando sentineld escanee la red local.", "dim")
	a.devEmpty.SetWrap(true)
	box.Append(a.devEmpty)
}

func newDeviceRow() deviceRowW {
	root := gtkui.NewBox(true, 3)
	row := deviceRowW{root: root, title: newLabel("", "row-title"), detail: newLabel("", "dim")}
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

func (a *app) updateDevices(snap dashboard.Snapshot, now time.Time) {
	for i, d := range snap.Devices {
		for i >= len(a.devRows) {
			row := newDeviceRow()
			a.devRows = append(a.devRows, row)
			a.devBox.Append(row.root)
		}
		row := a.devRows[i]
		row.root.SetVisible(true)
		title := d.Hostname
		if title == "" {
			title = d.IP
		}
		if title == "" {
			title = d.MAC
		}
		row.title.SetText(title)
		parts := []string{d.IP, d.MAC, d.Iface, d.Vendor}
		if !d.LastSeen.IsZero() {
			parts = append(parts, "visto "+relativeES(now, d.LastSeen))
		}
		row.detail.SetText(joinNonEmpty(" · ", parts...))
	}
	for _, row := range a.devRows[len(snap.Devices):] {
		row.root.SetVisible(false)
	}
	a.devEmpty.SetVisible(len(snap.Devices) == 0)
}

// --- Uso --------------------------------------------------------------------

func (a *app) buildUso() *gtkui.Box {
	box := pageBox()
	box.Append(newLabel("Monitor de tráfico", "section-title"))
	a.usoDayRx, a.usoDayTx = a.addUsagePair(box, "Hoy")
	a.usoMonthRx, a.usoMonthTx = a.addUsagePair(box, "Este mes")
	a.usoProjRx, a.usoProjTx = a.addUsagePair(box, "Proyección a fin de mes")
	box.Append(newLabel("La proyección estima el total del mes al ritmo de consumo actual.", "dim"))
	return box
}

func (a *app) addUsagePair(box *gtkui.Box, title string) (rateRow, rateRow) {
	box.Append(newLabel(title, "row-title"))
	rx := newRateRow()
	box.Append(rx.box())
	tx := newRateRow()
	box.Append(tx.box())
	return rx, tx
}

func (a *app) updateUso(snap dashboard.Snapshot) {
	u := snap.Usage
	set := func(prefix string, r rateRow, bytes, scale uint64) {
		r.label.SetText(prefix + dashboard.FormatBytes(bytes))
		r.bar.SetFraction(barFraction(float64(bytes), float64(scale)))
	}
	maxUint := func(vals ...uint64) uint64 {
		m := uint64(0)
		for _, v := range vals {
			if v > m {
				m = v
			}
		}
		return m
	}
	rxScale := maxUint(u.DayRxBytes, u.MonthRxBytes, u.ProjRxBytes)
	txScale := maxUint(u.DayTxBytes, u.MonthTxBytes, u.ProjTxBytes)
	set("↓ ", a.usoDayRx, u.DayRxBytes, rxScale)
	set("↑ ", a.usoDayTx, u.DayTxBytes, txScale)
	set("↓ ", a.usoMonthRx, u.MonthRxBytes, rxScale)
	set("↑ ", a.usoMonthTx, u.MonthTxBytes, txScale)
	set("↓ ", a.usoProjRx, u.ProjRxBytes, rxScale)
	set("↑ ", a.usoProjTx, u.ProjTxBytes, txScale)
}

// --- Eventos ----------------------------------------------------------------

type eventRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	labels        *gtkui.Label
}

func (a *app) buildEventos() *gtkui.Box {
	box := pageBox()
	box.Append(newLabel("Eventos y alertas", "section-title"))
	a.evSummary = newLabel("", "")
	box.Append(a.evSummary)
	a.evBox = gtkui.NewBox(true, 14)
	box.Append(a.evBox)
	a.evEmpty = newLabel("Sin eventos en las últimas 24 horas. Todo tranquilo.", "dim")
	a.evEmpty.SetWrap(true)
	box.Append(a.evEmpty)
	return box
}

func newEventRow() eventRowW {
	root := gtkui.NewBox(true, 3)
	row := eventRowW{root: root, title: newLabel("", "row-title"), detail: newLabel("", ""), labels: newLabel("", "dim")}
	root.Append(row.title)
	root.Append(row.detail)
	root.Append(row.labels)
	return row
}

func (a *app) updateEventos(snap dashboard.Snapshot) {
	a.evSummary.SetText(fmt.Sprintf("%d abiertos · %d en las últimas 24 horas", snap.EventsOpen, snap.Events24h))
	for i, ev := range snap.Events {
		for i >= len(a.evRows) {
			row := newEventRow()
			a.evRows = append(a.evRows, row)
			a.evBox.Append(row.root)
		}
		row := a.evRows[i]
		row.root.SetVisible(true)
		row.title.SetText(eventTitleES(ev.Type))
		state := "Cerrado"
		if ev.Open {
			state = "Abierto"
		}
		row.detail.SetText(joinNonEmpty(" · ", severityTitleES(ev.Severity), state,
			"desde "+dateTimeES(ev.StartedAt), "duración "+ev.Duration))
		row.labels.SetText(ev.Labels)
		row.labels.SetVisible(ev.Labels != "")
	}
	for _, row := range a.evRows[len(snap.Events):] {
		row.root.SetVisible(false)
	}
	a.evEmpty.SetVisible(len(snap.Events) == 0)
}
