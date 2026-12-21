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

// tickInterval is the fixed central timer tick. The data reload interval
// (1, 2 or 5 seconds, default 1) is a multiple of this tick and can be
// changed from Configuration & About without recreating timers.
const tickInterval = 1000 * time.Millisecond

// defaultRefreshSecs is the data reload interval until the user changes it.
const defaultRefreshSecs = 1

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

	// Central refresh state (single timer for the whole window).
	tickCount   int
	refreshSecs int
	paused      bool
	theme       string

	wifiList, wifiEmpty             *gtkui.Label
	stUsage, stEvents, stPing       *gtkui.Label
	cfgIntervalLabel, cfgThemeLabel *gtkui.Label
	cfgAuto                         *gtkui.CheckButton
}

// buildWindow creates the window content once, on first activation.
func (a *app) buildWindow(gtkApp *gtkui.Application) {
	win := gtkui.NewApplicationWindow(gtkApp)
	win.SetTitle("Network Inspector")
	win.SetDefaultSize(1140, 700)
	a.win = win
	a.refreshSecs = defaultRefreshSecs
	a.theme = "auto"

	header := gtkui.NewHeaderBar()
	refreshBtn := gtkui.NewButtonFromIconName("view-refresh")
	refreshBtn.SetTooltipText("Actualizar ahora")
	refreshBtn.ConnectClicked(func() { a.refresh() })
	header.PackStart(refreshBtn)
	a.statusLabel = newLabel("", "dim")
	header.PackEnd(a.statusLabel)
	win.SetTitlebar(header)

	win.AddCSS(cssForTheme(a.theme))

	network := pageBox()
	a.buildRedInto(network)
	network.Append(gtkui.NewSeparator(false))
	a.buildDevicesInto(network)

	stack := gtkui.NewStack()
	stack.AddTitled(scrolledPage(a.buildResumen()), "dashboard", "Dashboard")
	stack.AddTitled(scrolledPage(network), "network", "Network")
	stack.AddTitled(scrolledPage(a.buildUso()), "traffic", "Traffic")
	stack.AddTitled(scrolledPage(a.buildDiagnostics()), "diagnostics", "Diagnostics")
	stack.AddTitled(scrolledPage(a.buildWifi()), "wifi", "Wi-Fi")
	stack.AddTitled(scrolledPage(a.buildEventos()), "security", "Security")
	stack.AddTitled(scrolledPage(a.buildStats()), "statistics", "Statistics")
	stack.AddTitled(scrolledPage(a.buildConfig()), "config", "Configuration & About")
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
	gtkui.TimeoutAdd(int(tickInterval.Milliseconds()), func() bool {
		a.tick()
		return true
	})
}

// tick is the single central timer callback: it reloads the data every
// refreshSecs ticks (skipped entirely while paused) without ever stacking
// loads, because each reload is synchronous and short.
func (a *app) tick() {
	a.tickCount++
	if a.paused {
		return
	}
	if a.refreshSecs <= 1 || a.tickCount%a.refreshSecs == 0 {
		a.refresh()
	}
}

const cssBase = `
.title-big { font-size: 28px; font-weight: bold; }
.section-title { font-size: 19px; font-weight: bold; }
.row-title { font-weight: bold; }
.stat-value { font-size: 22px; font-weight: bold; }
.dim { opacity: 0.72; font-size: 92%; }
.card-title { font-weight: bold; }
frame { padding: 4px; }
`

// cssForTheme returns the stylesheet for "auto" (follows the system),
// "light" or "dark". Only the state colours differ between themes; the
// rest of the palette comes from the system GTK theme.
func cssForTheme(theme string) string {
	switch theme {
	case "light":
		return cssBase + ".ok { color: #2e7d32; }\n.bad { color: #c62828; }\n"
	case "dark":
		return cssBase + ".ok { color: #7cc47f; }\n.bad { color: #e57373; }\n"
	default:
		return cssBase + ".ok { color: #2e7d32; }\n.bad { color: #c62828; }\n" +
			"@media (prefers-color-scheme: dark) {\n" +
			"  .ok { color: #7cc47f; }\n  .bad { color: #e57373; }\n}\n"
	}
}

// applyTheme swaps the stylesheet (the single CSS provider is reloaded).
func (a *app) applyTheme(theme string) {
	a.theme = theme
	if a.win != nil {
		a.win.AddCSS(cssForTheme(theme))
	}
	names := map[string]string{"auto": "Automático", "light": "Claro", "dark": "Oscuro"}
	if a.cfgThemeLabel != nil {
		a.cfgThemeLabel.SetText("Tema actual: " + names[theme])
	}
}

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
	a.updateWifi(snap)
	a.updateStats(snap)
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
	a.updateWifi(empty)
	a.updateStats(empty)
}

// showLoadError keeps the last shown data and reports the failure.
func (a *app) showLoadError(err error) {
	a.statusLabel.SetText("Error de lectura")
	a.resError.SetText(fmt.Sprintf("No se pudieron leer los datos: %s\nSe reintentará en unos segundos; los valores mostrados pueden estar desactualizados.", err))
	a.resError.SetVisible(true)
}
