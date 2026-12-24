// modules/app/window.go
// The main window: header bar, grouped sidebar, appearance and the periodic refresh.
// Used by main.go; depends on page files, style.go, prefs.go, modules/dashboard/store and gtkui.
package main

import (
	"context"
	"errors"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/config"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/packets"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
	"github.com/dansrubio/dsrnet-sentinel/modules/stats"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// tickInterval is the fixed central timer tick. The data reload interval
// (1, 2 or 5 seconds, default 1) is a multiple of this tick and can be
// changed from Settings without recreating timers.
const tickInterval = 1000 * time.Millisecond

// minimizedRefreshTicks slows the reload cadence while the window is
// minimized: the expensive database and /proc reads happen once every ten
// ticks instead of every refresh interval.
const minimizedRefreshTicks = 10

// app holds the window widgets and the data source. Widget rows for the
// variable-length sections are created on demand and reused, hiding the
// extras, so a refresh never rebuilds (or flickers) the layout.
type app struct {
	tryOpen   func() (*store.Store, *dashboard.Loader, error)
	st        *store.Store
	loader    *dashboard.Loader
	storePath string
	win       *gtkui.ApplicationWindow
	prov      platform.Provider
	cfg       config.Config

	statusLabel *gtkui.Label
	refreshBtn  *gtkui.Button
	pauseBtn    *gtkui.Button
	paused      bool
	hp          *hostposPage

	// Preferences and where they live.
	prefs      prefs
	prefsPath  string
	dbPath     string
	dataDir    string
	theme      themeSpec
	charts     []*gtkui.Chart
	chartKinds map[*gtkui.Chart]string

	// Command palette and keyboard shortcut help overlays.
	paletteBtn        *gtkui.Button
	paletteBackdrop   *gtkui.Box
	palettePanel      *gtkui.Box
	paletteEntry      *gtkui.Entry
	paletteRows       []*gtkui.Button
	paletteRowTitles  []*gtkui.Label
	paletteRowDetails []*gtkui.Label
	paletteHint       *gtkui.Label
	paletteOpen       bool
	paletteSel        int
	paletteShown      []commandDef
	helpPanel         *gtkui.Box
	helpOpen          bool

	// Navigation of the current content.
	stack   *gtkui.Stack
	navBtns map[string]*gtkui.Button
	current string

	resError                                             *gtkui.Label
	resErrorCard                                         *gtkui.Box
	resIfaces, resDevices, resEvents, resDayRx, resDayTx *gtkui.Label
	resChart                                             trafficChartW
	ipFlow                                               *gtkui.FlowBox
	ipSig                                                string
	ipEmpty                                              *gtkui.Label
	copyNote                                             *gtkui.Label
	usoChart                                             trafficChartW
	ifaceBox                                             *gtkui.Box
	ifaceEmpty                                           *gtkui.Label
	ifaceRows                                            []ifaceRowW
	pingChart                                            latencyChartW
	connSummary                                          *gtkui.Label
	connBox                                              *gtkui.Box
	connEmpty                                            *gtkui.Label
	connRows                                             []connRowW
	connQuery                                            string
	procData                                             []domain.Process
	procErr                                              error
	procQuery                                            string
	procSort                                             processSortMode
	procSummary                                          *gtkui.Label
	procChart                                            *gtkui.DonutChart
	procChartCard                                        *gtkui.Box
	procLegendBox                                        *gtkui.Box
	procLegendRows                                       []processLegendRowW
	procMetric                                           processMetric
	procSlices                                           []processSlice
	procTopNames                                         map[string]bool
	procPrevCPU                                          map[int]time.Duration
	procPrevAt                                           time.Time
	procBox                                              *gtkui.Box
	procEmpty                                            *gtkui.Label
	procRows                                             []processRowW
	routeSummary                                         *gtkui.Label
	routeBox                                             *gtkui.Box
	routeEmpty                                           *gtkui.Label
	routeRows                                            []routeRowW
	routeData                                            []domain.Route
	routeErr                                             error
	routeQuery                                           string
	neighborSummary                                      *gtkui.Label
	neighborBox                                          *gtkui.Box
	neighborEmpty                                        *gtkui.Label
	neighborRows                                         []neighborRowW
	neighborData                                         []domain.Neighbor
	neighborErr                                          error
	neighborQuery                                        string
	pingBox                                              *gtkui.Box
	pingEmpty                                            *gtkui.Label
	pingRows                                             []pingRowW
	devBox                                               *gtkui.Box
	devEmpty                                             *gtkui.Label
	devNote                                              *gtkui.Label
	devRows                                              []*deviceRowW
	devSnapshot                                          dashboard.Snapshot
	devNow                                               time.Time
	devQuery                                             string
	usoDayRx, usoDayTx, usoMonthRx, usoMonthTx           valueRow
	usoProjRx, usoProjTx                                 valueRow
	evSummary                                            *gtkui.Label
	evBox                                                *gtkui.Box
	evEmpty                                              *gtkui.Label
	evRows                                               []eventRowW
	evData                                               []dashboard.EventRow
	evOpen, ev24h                                        int64
	evQuery                                              string

	// Live packet capture and PCAP pages.
	captureCancel     context.CancelFunc
	captureEvents     chan captureEvent
	captureIface      string
	captureIfaceNames []string
	captureRunning    bool
	captureTotal      int
	captureFrames     []packets.Frame
	captureErr        error
	captureIfaceDrop  *gtkui.DropDown
	captureIfaceSlot  *gtkui.Box
	captureStartBtn   *gtkui.Button
	captureStopBtn    *gtkui.Button
	captureStatus     *gtkui.Label
	captureSummary    *gtkui.Label
	pktBox            *gtkui.Box
	pktEmpty          *gtkui.Label
	pktRows           []packetRowW
	protoSummary      *gtkui.Label
	protoChart        *gtkui.DonutChart
	protoChartCard    *gtkui.Box
	protoLegendBox    *gtkui.Box
	protoLegendRows   []processLegendRowW
	protoBox          *gtkui.Box
	protoEmpty        *gtkui.Label
	protoRows         []protoRowW
	protoQuery        string
	pktQuery          string
	pcapSummary       *gtkui.Label
	pcapEntry         *gtkui.Entry
	pcapStatus        *gtkui.Label

	// Interactive diagnostics; jobs run off the GTK thread and report back via IdleAdd.
	diagTools map[string]*diagTool

	// Live socket snapshot shared by Connections and Security.
	conns   []domain.Connection
	connErr error

	// Security monitor.
	secSummary, secListen, secInbound, secOutbound, secLocal *gtkui.Label
	secFindingBox, secConnBox                                *gtkui.Box
	secFindingEmpty, secConnSummary, secConnEmpty            *gtkui.Label
	secFindingRows                                           []findingRowW
	secConnRows                                              []connRowW

	// Wi-Fi analyzer.
	wifiBox, wifiScanBox                       *gtkui.Box
	wifiEmpty, wifiScanStatus, wifiScanSummary *gtkui.Label
	wifiScanEmpty                              *gtkui.Label
	wifiScanBtn                                *gtkui.Button
	wifiIfaceRows                              []wifiIfaceRowW
	wifiScanRows                               []wifiNetRowW
	wifiIfaceNames                             []string
	wifiConnected                              map[string]struct{}
	wifiNetworks                               []domain.WifiNetwork
	wifiQuery                                  string
	wifiScanHint                               string
	wifiScanHintBad                            bool
	wifiScanning                               bool
	wifiScanSeq                                int
	wifiScanCancel                             context.CancelFunc

	// Central refresh state (single timer for the whole window).
	tickCount int

	// Background load state: only one load runs at a time; all widget changes
	// happen on the GTK thread through gtkui.IdleAdd.
	refreshSeq    int
	refreshBusy   bool
	refreshAgain  bool
	refreshCancel context.CancelFunc
	closed        bool

	// Statistics history; loads run off the GTK thread and report back via IdleAdd.
	statsPreset        int
	statsSeq           int
	statsLoading       bool
	statsCancel        context.CancelFunc
	statsSnap          *stats.Snapshot
	statsLoadedAt      time.Time
	statsStatus        *gtkui.Label
	statsChart         *gtkui.Chart
	statsChartEmpty    *gtkui.Label
	statsChartMeta     *gtkui.Label
	statsReloadBtn     *gtkui.Button
	statsBucketSummary *gtkui.Label
	statsBucketBox     *gtkui.Box
	statsBucketEmpty   *gtkui.Label
	statsBucketRows    []statsRowW
	statsPeaksBox      *gtkui.Box
	statsPeaksEmpty    *gtkui.Label
	statsPeaksRows     []statsRowW
	statsIfaceBox      *gtkui.Box
	statsIfaceEmpty    *gtkui.Label
	statsIfaceRows     []statsRowW
	statsDestSummary   *gtkui.Label
	statsDestBox       *gtkui.Box
	statsDestEmpty     *gtkui.Label
	statsDestRows      []statsRowW
	statsProtoBox      *gtkui.Box
	statsProtoEmpty    *gtkui.Label
	statsProtoRows     []statsRowW
	statsEventBox      *gtkui.Box
	statsEventEmpty    *gtkui.Label
	statsEventRows     []statsRowW
	statsExportEntry   *gtkui.Entry
	statsExportStatus  *gtkui.Label

	stUsage, stEvents, stPing *gtkui.Label

	// About page avatar, easter egg animation, unlockable themes and motif.
	avatarFile      string
	avatarPath      string
	avatarView      *gtkui.Avatar
	avatarBtn       *gtkui.Button
	avatarCancel    context.CancelFunc
	avatarEgg       easterEggState
	avatarAnimating bool
	avatarAnimSeq   uint64
	avatarAnimStart time.Time
	aboutUnlock     *gtkui.Label
	motif           *gtkui.Motif
	backdrop        *gtkui.Backdrop
	extrasCard      *gtkui.Box
	redeemCard      *gtkui.Box
}

type navGroup struct {
	title string
	items []navItem
}

// navGroups is the order of the modules in the sidebar. It is a function
// because the pages themselves can rebuild the sidebar (language change).
func navGroups() []navGroup {
	return []navGroup{
		{"group.monitor", []navItem{
			{"overview", "view-grid-symbolic", (*app).buildResumen},
			{"network", "network-wired-symbolic", (*app).buildRed},
			{"connections", "network-server-symbolic", (*app).buildConnections},
			{"devices", "computer-symbolic", (*app).buildDevices},
			{"processes", "utilities-system-monitor-symbolic", (*app).buildProcesses},
			{"routes", "go-jump-symbolic", (*app).buildRoutes},
			{"neighbors", "address-book-new-symbolic", (*app).buildNeighbors},
			{"statistics", "view-list-ordered-symbolic", (*app).buildStats},
		}},
		{"group.traffic", []navItem{
			{"traffic", "network-transmit-receive-symbolic", (*app).buildUso},
			{"packets", "view-list-bullet-symbolic", (*app).buildPackets},
			{"protocols", "view-sort-ascending-symbolic", (*app).buildProtocols},
			{"pcap", "document-save-symbolic", (*app).buildPCAP},
		}},
		{"group.analysis", []navItem{
			{"events", "dialog-warning-symbolic", (*app).buildEventos},
			{"security", "security-high-symbolic", (*app).buildSecurity},
			{"diagnostics", "applications-engineering-symbolic", (*app).buildDiagnostics},
			{"wifi", "network-wireless-symbolic", (*app).buildWifi},
		}},
		{"group.hostpos", []navItem{
			{"hostpos-dashboard", "utilities-system-monitor-symbolic", (*app).buildHostposDashboard},
			{"hostpos-devices", "computer-symbolic", (*app).buildHostposDevices},
			{"hostpos-connections", "network-server-symbolic", (*app).buildHostposConnections},
			{"hostpos-access", "security-high-symbolic", (*app).buildHostposAccess},
			{"hostpos-config", "network-wireless-symbolic", (*app).buildHostposConfig},
			{"hostpos-traffic", "network-transmit-receive-symbolic", (*app).buildHostposTraffic},
			{"hostpos-registry", "applications-engineering-symbolic", (*app).buildHostposRegistry},
		}},
		{"group.app", []navItem{
			{"settings", "preferences-system-symbolic", (*app).buildSettings},
			{"about", "help-about-symbolic", (*app).buildAbout},
		}},
	}
}

type navItem struct {
	name, icon string
	build      func(*app) *gtkui.Box
}

// tr translates a message key into the selected language.
func (a *app) tr(key string, args ...any) string { return a.prefs.Language.t(key, args...) }

// buildWindow creates the window once, on first activation.
func (a *app) buildWindow(gtkApp *gtkui.Application) {
	win := gtkui.NewApplicationWindow(gtkApp)
	win.SetTitle("Network Inspector")
	win.SetDefaultSize(1140, 740)
	a.win = win

	header := gtkui.NewHeaderBar()
	a.refreshBtn = gtkui.NewButtonFromIconName("view-refresh-symbolic")
	a.refreshBtn.ConnectClicked(a.refreshNow)
	header.PackStart(a.refreshBtn)
	a.paused = a.prefs.StartPaused
	a.pauseBtn = gtkui.NewButton()
	a.pauseBtn.ConnectClicked(a.togglePause)
	header.PackStart(a.pauseBtn)
	a.paletteBtn = gtkui.NewButtonFromIconName("system-search-symbolic")
	a.paletteBtn.ConnectClicked(a.openPalette)
	header.PackStart(a.paletteBtn)
	a.updatePauseButton()
	a.statusLabel = newLabel("", "dim")
	header.PackEnd(a.statusLabel)
	win.SetTitlebar(header)
	win.ConnectKeys(a.onKey)

	a.applyTheme()
	a.statsPreset = statsDefaultPreset
	a.current = navGroups()[0].items[0].name
	if a.prov.Paths != nil {
		a.avatarFile = avatarCachePath(a.prov.Paths.CacheDir())
		a.avatarPath = existingAvatar(a.avatarFile)
	}
	a.buildContent()

	win.ConnectCloseRequest(func() bool {
		a.closed = true
		a.refreshSeq++
		a.refreshAgain = false
		if a.refreshCancel != nil {
			a.refreshCancel()
			a.refreshCancel = nil
		}
		if a.avatarCancel != nil {
			a.avatarCancel()
			a.avatarCancel = nil
		}
		a.refreshBusy = false
		a.stopDiagnostics()
		a.stopWifiScan()
		a.stopCapture()
		a.stopStats()
		a.stopHostpos()
		if a.st != nil {
			_ = a.st.Close()
			a.st = nil
		}
		return false
	})

	win.Present()
	a.refresh()
	a.startAvatar()
	gtkui.TimeoutAdd(int(tickInterval.Milliseconds()), func() bool {
		a.tick()
		return true
	})
}

// buildContent creates the sidebar and pages in the current language. It runs
// at start and again when the language changes.
func (a *app) buildContent() {
	a.refreshBtn.SetTooltipText(a.tr("header.refresh"))
	if a.paletteBtn != nil {
		a.paletteBtn.SetTooltipText(a.tr("header.paletteTip"))
		a.paletteBtn.SetAccessibleLabel(a.tr("header.palette"))
	}
	a.updatePauseButton()
	a.resetPaletteState()
	a.stopDiagnostics()
	a.stopWifiScan()
	a.stopCapture()
	a.stopStats()
	a.stopHostpos()
	a.hp = nil
	a.diagTools = nil
	// The rows belong to the previous pages; they are created again on demand.
	a.ifaceRows, a.pingRows, a.connRows, a.procRows, a.routeRows, a.neighborRows, a.devRows, a.evRows =
		nil, nil, nil, nil, nil, nil, nil, nil
	a.procChart, a.procChartCard, a.procLegendBox, a.procLegendRows = nil, nil, nil, nil
	a.procData, a.procErr = nil, nil
	a.procSlices, a.procTopNames = nil, nil
	a.procPrevCPU, a.procPrevAt = nil, time.Time{}
	a.statsStatus, a.statsChart, a.statsChartEmpty, a.statsChartMeta, a.statsReloadBtn = nil, nil, nil, nil, nil
	a.statsBucketSummary, a.statsBucketBox, a.statsBucketEmpty = nil, nil, nil
	a.statsPeaksBox, a.statsPeaksEmpty = nil, nil
	a.statsIfaceBox, a.statsIfaceEmpty = nil, nil
	a.statsDestSummary, a.statsDestBox, a.statsDestEmpty = nil, nil, nil
	a.statsProtoBox, a.statsProtoEmpty = nil, nil
	a.statsEventBox, a.statsEventEmpty = nil, nil
	a.statsExportEntry, a.statsExportStatus = nil, nil
	a.statsBucketRows, a.statsPeaksRows, a.statsIfaceRows = nil, nil, nil
	a.statsDestRows, a.statsProtoRows, a.statsEventRows = nil, nil, nil
	a.statsSnap, a.statsLoadedAt, a.statsLoading = nil, time.Time{}, false
	a.secFindingRows, a.secConnRows = nil, nil
	a.secSummary, a.secListen, a.secInbound, a.secOutbound, a.secLocal = nil, nil, nil, nil, nil
	a.secFindingBox, a.secConnBox, a.secFindingEmpty = nil, nil, nil
	a.secConnSummary, a.secConnEmpty = nil, nil
	a.conns, a.connErr = nil, nil
	a.wifiIfaceRows, a.wifiScanRows = nil, nil
	a.wifiIfaceNames, a.wifiConnected = nil, nil
	a.wifiNetworks, a.wifiScanHint, a.wifiScanHintBad = nil, "", false
	a.wifiBox, a.wifiScanBox, a.wifiEmpty = nil, nil, nil
	a.wifiScanStatus, a.wifiScanSummary, a.wifiScanEmpty, a.wifiScanBtn = nil, nil, nil, nil
	a.wifiScanCancel = nil
	a.ipSig, a.charts, a.chartKinds = "", nil, nil
	a.pktRows, a.protoRows = nil, nil
	a.captureIfaceDrop, a.captureIfaceSlot, a.captureStartBtn, a.captureStopBtn = nil, nil, nil, nil
	a.captureStatus, a.captureSummary, a.pktBox, a.pktEmpty = nil, nil, nil, nil
	a.protoSummary, a.protoBox, a.protoEmpty = nil, nil, nil
	a.protoChart, a.protoChartCard, a.protoLegendBox, a.protoLegendRows = nil, nil, nil, nil
	a.pcapSummary, a.pcapEntry, a.pcapStatus = nil, nil, nil
	a.captureIfaceNames = nil
	a.avatarView, a.avatarBtn = nil, nil
	a.aboutUnlock, a.motif, a.backdrop, a.extrasCard, a.redeemCard = nil, nil, nil, nil, nil
	a.avatarAnimSeq++
	a.avatarAnimating = false

	a.backdrop = gtkui.NewBackdrop()
	a.stack = gtkui.NewStack()
	a.stack.SetCrossfade(140)
	a.stack.SetHExpand(true)
	a.navBtns = make(map[string]*gtkui.Button)
	nav := gtkui.NewBox(true, 2)
	nav.AddCSSClass("sidebar")
	nav.SetSizeRequest(240, -1)
	for _, group := range navGroups() {
		nav.Append(newLabel(a.tr(group.title), "nav-group"))
		for _, item := range group.items {
			a.stack.AddNamed(scrolledPage(item.build(a)), item.name)
			content := gtkui.NewBox(false, 10)
			content.Append(gtkui.NewImageFromIconName(item.icon))
			content.Append(newWrapLabel(a.tr("nav."+item.name), ""))
			btn := gtkui.NewButton()
			btn.SetChild(content)
			btn.AddCSSClass("nav-item")
			btn.SetTooltipText(a.tr("tip." + item.name))
			btn.ConnectClicked(func() { a.showPage(item.name) })
			a.navBtns[item.name] = btn
			nav.Append(btn)
		}
	}

	side := gtkui.NewScrolledWindow()
	side.SetChild(nav)
	side.SetSizeRequest(240, -1)
	mainBox := gtkui.NewBox(false, 0)
	mainBox.SetHExpand(true)
	mainBox.SetVExpand(true)
	mainBox.Append(side)
	mainBox.Append(a.stack)
	overlay := gtkui.NewOverlay()
	overlay.SetChild(a.backdrop)
	overlay.AddOverlay(mainBox)
	a.win.SetChild(overlay)
	a.buildPaletteOverlay(overlay)
	a.styleMotif()
	a.styleBackdrop()
	a.updatePacketViews()
	a.showPage(a.current)
}

// refreshNow invalidates cached usage and starts an explicit reload.
func (a *app) refreshNow() {
	a.statsLoadedAt = time.Time{}
	if a.loader != nil {
		a.loader.InvalidateUsage()
	}
	a.refresh()
}

// togglePause flips the automatic refresh pause state.
func (a *app) togglePause() {
	a.paused = !a.paused
	a.updatePauseButton()
}

// showPage switches to the named page and marks it in the sidebar.
func (a *app) showPage(name string) {
	if btn := a.navBtns[a.current]; btn != nil {
		btn.RemoveCSSClass("selected")
	}
	a.current = name
	a.navBtns[name].AddCSSClass("selected")
	a.stack.SetVisibleChildName(name)
	if a.hp != nil && isHostposPage(name) {
		a.hp.pageActivated(name)
	}
	if name == "statistics" {
		a.maybeLoadStats(time.Now())
	}
}

// setLanguage saves the choice and rebuilds the texts, staying on the page.
func (a *app) setLanguage(l lang) {
	if l == a.prefs.Language {
		return
	}
	a.prefs.Language = l
	a.buildContent()
	a.refresh()
	a.savePrefs() // after refresh, so a failure stays visible in the header
}

// setTheme saves and applies the selected base and palette identifier.
func (a *app) setTheme(theme string) {
	a.prefs.Theme = normalizeThemeID(theme)
	a.applyTheme()
	a.savePrefs()
}

// startAvatar downloads the GitHub profile photo in the background the first
// time the About page needs it; failures leave the neutral placeholder.
func (a *app) startAvatar() {
	if a.closed || a.avatarFile == "" || a.avatarPath != "" || a.avatarCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.avatarCancel = cancel
	file := a.avatarFile
	go func() {
		path, err := fetchAvatar(ctx, avatarClient, avatarURL, file, avatarMaxBytes)
		cancel()
		gtkui.IdleAdd(func() {
			if a.closed || a.avatarCancel == nil {
				return
			}
			a.avatarCancel = nil
			if err != nil || path == "" {
				return
			}
			a.avatarPath = path
			a.fillAvatar()
		})
	}()
}

// applyTheme reloads the single CSS provider with the matching palette and
// refreshes every custom-painted widget and appearance option.
func (a *app) applyTheme() {
	a.theme = resolveThemeFor(a.prefs.Theme, gtkui.SystemPrefersDark())
	gtkui.SetPreferDark(a.theme.Dark)
	if a.win != nil {
		a.win.AddCSS(stylesheet(a.theme))
		a.applyWindowOptions()
	}
	first, second, grid := chartPalette(a.theme)
	for _, c := range a.charts {
		c.SetColors(first, second, grid)
		c.SetChrome(a.theme.Colors["text"], a.theme.Colors["surface"])
		c.SetFilled(a.prefs.ChartFill)
		a.updateChartThreshold(c)
	}
	colors := donutPalette(a.theme)
	if a.procChart != nil {
		a.procChart.SetColors(colors, a.theme.Colors["text"], a.theme.Colors["border"])
	}
	for i, row := range a.procLegendRows {
		row.dot.SetColor(colors[i%len(colors)])
	}
	if a.protoChart != nil {
		a.protoChart.SetColors(colors, a.theme.Colors["text"], a.theme.Colors["border"])
	}
	for i, row := range a.protoLegendRows {
		row.dot.SetColor(colors[i%len(colors)])
	}
	if a.avatarView != nil {
		a.avatarView.SetColors(a.theme.Colors["bg"], a.theme.Colors["accent"], a.theme.Colors["text"])
	}
	a.styleMotif()
	a.styleBackdrop()
	if a.extrasCard != nil {
		a.extrasCard.SetVisible(a.prefs.ExtrasUnlocked)
	}
	if a.redeemCard != nil {
		a.redeemCard.SetVisible(a.prefs.ExtrasUnlocked)
	}
}

// applyWindowOptions toggles the compact density and reduced-motion classes.
func (a *app) applyWindowOptions() {
	if a.win == nil {
		return
	}
	if a.prefs.Compact {
		a.win.AddCSSClass("compact")
	} else {
		a.win.RemoveCSSClass("compact")
	}
	if a.prefs.ReduceMotion {
		a.win.AddCSSClass("reduce-motion")
	} else {
		a.win.RemoveCSSClass("reduce-motion")
	}
}

// styleMotif shows the illustrated motif banner only for extra themes.
func (a *app) styleMotif() {
	if a.motif == nil {
		return
	}
	if a.theme.Extra && a.theme.Motif != "" {
		a.motif.SetMotif(a.theme.Motif, a.theme.Colors["accent"],
			a.theme.Colors["text"], a.theme.Colors["surface"], a.theme.Colors["bg"])
		a.motif.SetImage(backgroundImage(a.theme.Background))
		a.motif.SetVisible(true)
		return
	}
	a.motif.SetVisible(false)
}

// styleBackdrop paints the full-window illustrated wallpaper behind the
// translucent surfaces of extra themes and clears it for regular themes.
func (a *app) styleBackdrop() {
	extra := a.theme.Extra && a.theme.Motif != ""
	if a.win != nil {
		if extra {
			a.win.AddCSSClass("extra-theme")
		} else {
			a.win.RemoveCSSClass("extra-theme")
		}
	}
	if a.backdrop == nil {
		return
	}
	if extra {
		a.backdrop.SetBackdrop(a.theme.Motif, a.theme.Colors["accent"],
			a.theme.Colors["text"], a.theme.Colors["surface"], a.theme.Colors["bg"])
		a.backdrop.SetImage(backgroundImage(a.theme.Background))
		a.backdrop.SetVisible(true)
		return
	}
	a.backdrop.SetImage(nil)
	a.backdrop.SetVisible(false)
}

// updatePauseButton refreshes the pause/resume label, icon and tooltip.
func (a *app) updatePauseButton() {
	if a.pauseBtn == nil {
		return
	}
	icon, label, tip := "media-playback-pause-symbolic", a.tr("header.pause"), a.tr("header.pauseTip")
	if a.paused {
		icon, label, tip = "media-playback-start-symbolic", a.tr("header.resume"), a.tr("header.resumeTip")
	}
	content := gtkui.NewBox(false, 6)
	content.Append(gtkui.NewImageFromIconName(icon))
	content.Append(gtkui.NewLabel(label))
	a.pauseBtn.SetChild(content)
	a.pauseBtn.SetTooltipText(tip)
}

// tick is the single central timer callback: it reloads the data every
// refreshSecs ticks (skipped entirely while paused) without stacking loads.
func (a *app) tick() {
	if a.closed {
		return
	}
	a.tickCount++
	a.drainCapture()
	a.tickHostpos()
	if themeIsAuto(a.prefs.Theme) && gtkui.SystemPrefersDark() != a.theme.Dark {
		a.applyTheme()
	}
	if a.paused || !a.prefs.AutoRefresh {
		return
	}
	minimized := a.win != nil && a.win.IsMinimized()
	if shouldRefresh(a.tickCount, a.prefs.RefreshSecs, minimized) {
		a.refresh()
	}
}

// shouldRefresh reports whether the central timer should reload on this tick.
// A minimized window reloads once every minimizedRefreshTicks regardless of
// the configured interval; a zero or negative interval falls back to 1.
func shouldRefresh(tick, refreshSecs int, minimized bool) bool {
	if refreshSecs <= 0 {
		refreshSecs = 1
	}
	if minimized {
		return tick%minimizedRefreshTicks == 0
	}
	return tick%refreshSecs == 0
}

// refresh starts a background reload of every section. Only one load runs at
// a time; explicit requests while busy are coalesced into one follow-up. All
// widget updates stay on the GTK thread through IdleAdd, so slow database
// reads never freeze navigation. A missing store or a read error is shown to
// the user in plain language instead of failing silently.
func (a *app) refresh() {
	if a.closed {
		return
	}
	if a.refreshBusy {
		a.refreshAgain = true
		return
	}
	a.refreshBusy = true
	a.refreshSeq++
	seq := a.refreshSeq
	ctx, cancel := context.WithCancel(context.Background())
	a.refreshCancel = cancel
	prov := a.prov
	loader := a.loader
	tryOpen := a.tryOpen
	go func() {
		now := time.Now()
		// Live host reads run in parallel with the database load so slow
		// /proc or Wi-Fi queries never block the GTK thread or extend the
		// refresh latency. The buffered channel lets an unneeded collector
		// finish without blocking.
		liveCh := make(chan liveSnapshot, 1)
		go func() {
			liveCh <- collectLive(ctx, defaultLiveReaders(prov), liveReadTimeout)
		}()
		var opened *store.Store
		if loader == nil {
			st, ld, err := tryOpen()
			if err != nil {
				a.finishRefresh(seq, now, dashboard.Snapshot{}, <-liveCh, nil, nil, err)
				return
			}
			opened, loader = st, ld
		}
		snap, err := loader.Load(ctx)
		live := liveSnapshot{}
		if err == nil || loader == nil {
			live = <-liveCh
		}
		a.finishRefresh(seq, now, snap, live, opened, loader, err)
	}()
}

// finishRefresh hands a background load result back to the GTK loop.
func (a *app) finishRefresh(seq int, now time.Time, snap dashboard.Snapshot, live liveSnapshot,
	opened *store.Store, loader *dashboard.Loader, loadErr error) {
	gtkui.IdleAdd(func() {
		a.applyRefresh(seq, now, snap, live, opened, loader, loadErr)
	})
}

// applyRefresh renders a completed load on the GTK thread. Results from a
// superseded request or a closed window are dropped; a store opened by a
// dropped request is closed here.
func (a *app) applyRefresh(seq int, now time.Time, snap dashboard.Snapshot, live liveSnapshot,
	opened *store.Store, loader *dashboard.Loader, loadErr error) {
	if a.closed || seq != a.refreshSeq {
		if opened != nil {
			_ = opened.Close()
		}
		return
	}
	a.refreshBusy = false
	if a.refreshCancel != nil {
		a.refreshCancel()
		a.refreshCancel = nil
	}
	if opened != nil && loader != nil {
		a.st, a.loader = opened, loader
	}
	if loadErr != nil {
		if opened == nil && loader == nil {
			a.showNoData(loadErr, live)
		} else {
			a.showLoadError(loadErr)
		}
		a.continueRefresh()
		return
	}
	a.resErrorCard.SetVisible(false)
	a.updateCaptureInterfaces(snap)
	a.updateResumen(snap)
	a.updateRed(snap, now)
	a.updateConnections(live)
	a.updateSecurity()
	a.updateProcesses(live)
	a.updateRoutes(live)
	a.updateNeighbors(live)
	a.updateDevices(snap, now)
	a.updateUso(snap)
	a.updateEventos(snap)
	a.updateWifi(snap, live)
	a.updateStats(snap)
	a.maybeLoadStats(now)
	if snap.Stale {
		a.statusLabel.SetText(a.tr("status.stale"))
	} else {
		a.statusLabel.SetText("")
	}
	a.continueRefresh()
}

// continueRefresh runs one coalesced explicit reload after the previous load.
func (a *app) continueRefresh() {
	if a.refreshAgain && !a.closed {
		a.refreshAgain = false
		a.refresh()
	}
}

// showNoData explains, in the overview, that there is nothing to show yet and what
// to do about it; the other sections render their empty states.
func (a *app) showNoData(err error, live liveSnapshot) {
	a.statusLabel.SetText(a.tr("status.none"))
	reason := err.Error()
	var missing missingDBError
	if errors.As(err, &missing) {
		reason = a.tr("error.noDB", missing.path)
	}
	a.resError.SetText(a.tr("error.open", reason))
	a.resErrorCard.SetVisible(true)
	empty := dashboard.Snapshot{}
	a.updateIPs(empty)
	a.updateTrafficChart(a.resChart, nil)
	a.updateRed(empty, time.Now())
	a.updateConnections(live)
	a.updateSecurity()
	a.updateProcesses(live)
	a.updateRoutes(live)
	a.updateNeighbors(live)
	a.updateDevices(empty, time.Now())
	a.updateUso(empty)
	a.updateEventos(empty)
	a.updateWifi(empty, live)
	a.updateStats(empty)
	a.stopStats()
	a.statsSnap = nil
	a.statsLoadedAt = time.Time{}
	a.clearStatsView("stats.noHistory")
	a.setStatsStatus("", false)
}

// showLoadError keeps the last shown data and reports the failure.
func (a *app) showLoadError(err error) {
	a.statusLabel.SetText(a.tr("status.readError"))
	a.resError.SetText(a.tr("error.read", err.Error()))
	a.resErrorCard.SetVisible(true)
}
