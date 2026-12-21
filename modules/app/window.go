// modules/app/window.go
// The main window: header bar, section sidebar and the periodic refresh.
// Used by main.go; depends on modules/dashboard, modules/store and the minimal GTK binding (gtkui).
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// refreshInterval is how often the sections reload in the background.
const refreshInterval = 2000 * time.Millisecond

// app holds the window widgets and the data source. Widget rows for the
// variable-length sections are created on demand and reused, hiding the
// extras, so a refresh never rebuilds (or flickers) the layout.
type app struct {
	tryOpen   func() (*store.Store, *dashboard.Loader, error)
	st        *store.Store
	loader    *dashboard.Loader
	storePath string
	win       *gtkui.ApplicationWindow

	statusLabel *gtkui.Label

	resState, resUpdated, resGeo, resError               *gtkui.Label
	resIfaces, resDevices, resEvents, resDayRx, resDayTx *gtkui.Label
	ifaceBox                                             *gtkui.Box
	ifaceEmpty                                           *gtkui.Label
	ifaceRows                                            []ifaceRowW
	pingBox                                              *gtkui.Box
	pingEmpty                                            *gtkui.Label
	pingRows                                             []pingRowW
	devBox                                               *gtkui.Box
	devEmpty                                             *gtkui.Label
	devRows                                              []deviceRowW
	usoDayRx, usoDayTx, usoMonthRx, usoMonthTx           rateRow
	usoProjRx, usoProjTx                                 rateRow
	evSummary                                            *gtkui.Label
	evBox                                                *gtkui.Box
	evEmpty                                              *gtkui.Label
	evRows                                               []eventRowW
}

// buildWindow creates the window content once, on first activation.
func (a *app) buildWindow(gtkApp *gtkui.Application) {
	win := gtkui.NewApplicationWindow(gtkApp)
	win.SetTitle("dsrnet-sentinel")
	win.SetDefaultSize(1060, 660)
	a.win = win

	header := gtkui.NewHeaderBar()
	refreshBtn := gtkui.NewButtonFromIconName("view-refresh")
	refreshBtn.SetTooltipText("Actualizar ahora")
	refreshBtn.ConnectClicked(func() { a.refresh() })
	header.PackStart(refreshBtn)
	a.statusLabel = newLabel("", "dim")
	header.PackEnd(a.statusLabel)
	win.SetTitlebar(header)

	win.AddCSS(cssText)

	stack := gtkui.NewStack()
	stack.AddTitled(scrolledPage(a.buildResumen()), "resumen", "Resumen")
	stack.AddTitled(scrolledPage(a.buildRed()), "red", "Red")
	stack.AddTitled(scrolledPage(a.buildDevices()), "dispositivos", "Dispositivos")
	stack.AddTitled(scrolledPage(a.buildUso()), "uso", "Uso")
	stack.AddTitled(scrolledPage(a.buildEventos()), "eventos", "Eventos")
	stack.SetHExpand(true)

	sidebar := gtkui.NewStackSidebar()
	sidebar.SetStack(stack)

	mainBox := gtkui.NewBox(false, 0)
	mainBox.Append(sidebar)
	mainBox.Append(stack)
	win.SetChild(mainBox)

	win.ConnectCloseRequest(func() bool {
		if a.st != nil {
			_ = a.st.Close()
			a.st = nil
		}
		return false
	})

	win.Present()
	a.refresh()
	gtkui.TimeoutAdd(int(refreshInterval.Milliseconds()), func() bool {
		a.refresh()
		return true
	})
}

const cssText = `
.title-big { font-size: 28px; font-weight: bold; }
.section-title { font-size: 19px; font-weight: bold; }
.row-title { font-weight: bold; }
.stat-value { font-size: 22px; font-weight: bold; }
.dim { opacity: 0.72; font-size: 92%; }
.ok { color: #2e7d32; }
.bad { color: #c62828; }
@media (prefers-color-scheme: dark) {
  .ok { color: #7cc47f; }
  .bad { color: #e57373; }
}
`

// refresh reloads every section. A missing store or a read error is shown to
// the user in plain language instead of failing silently.
func (a *app) refresh() {
	now := time.Now()
	if a.loader == nil {
		st, loader, err := a.tryOpen()
		if err != nil {
			a.showNoData(err)
			return
		}
		a.st, a.loader = st, loader
	}
	snap, err := a.loader.Load(context.Background())
	if err != nil {
		a.showLoadError(err)
		return
	}
	a.resError.SetVisible(false)
	a.updateResumen(snap, now)
	a.updateRed(snap, now)
	a.updateDevices(snap, now)
	a.updateUso(snap)
	a.updateEventos(snap)
	if snap.Stale {
		a.statusLabel.SetText("Sin datos recientes")
	} else {
		a.statusLabel.SetText("En vivo · actualizado ahora")
	}
}

// showNoData explains, in Resumen, that there is nothing to show yet and what
// to do about it; the other sections render their empty states.
func (a *app) showNoData(err error) {
	a.statusLabel.SetText("Sin datos")
	a.resState.SetText("Sin datos todavía")
	setStateClass(a.resState, false)
	a.resUpdated.SetText("")
	a.resGeo.SetVisible(false)
	a.resError.SetText(fmt.Sprintf("No se pudo abrir la base de datos:\n%s\n\nInicia el servicio con «sentineld» (o ejecútalo con --foreground) y los datos aparecerán aquí automáticamente en unos segundos.", err))
	a.resError.SetVisible(true)
	empty := dashboard.Snapshot{}
	a.updateRed(empty, time.Now())
	a.updateDevices(empty, time.Now())
	a.updateUso(empty)
	a.updateEventos(empty)
}

// showLoadError keeps the last shown data and reports the failure.
func (a *app) showLoadError(err error) {
	a.statusLabel.SetText("Error de lectura")
	a.resError.SetText(fmt.Sprintf("No se pudieron leer los datos: %s\nSe reintentará en unos segundos; los valores mostrados pueden estar desactualizados.", err))
	a.resError.SetVisible(true)
}
