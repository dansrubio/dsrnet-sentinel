// modules/tui/model.go
// Bubble Tea model of the read-only TUI: tabs, viewport, refresh ticker and dispatch.
// Depends on bubbletea, bubbles/viewport and bubbles/key; reads only via *store.Reader
// inside tea.Cmd loaders, never writes to the store.

package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// Tab indexes of the six TUI views.
const (
	tabSummary = iota
	tabNetwork
	tabDiagnostics
	tabDevices
	tabUsage
	tabAlerts
	tabCount = tabAlerts + 1
)

const (
	defaultTickInterval = 2 * time.Second
	defaultAlertsWindow = 24 * time.Hour
	staleThreshold      = 30 * time.Second
	loaderTimeout       = 3 * time.Second
	headerLines         = 1
	footerLines         = 1
)

// tabNames holds the header labels in tab order.
var tabNames = [tabCount]string{
	"Summary", "Network", "Diagnostics", "Devices", "Usage", "Alerts",
}

// Options configures a Model. Reader is required and must be read-only.
type Options struct {
	Reader    *store.Reader    // required; the TUI never writes to the store
	StorePath string           // display in header when there is room
	Clock     func() time.Time // default time.Now
	Interval  time.Duration    // default 2s
	Window    time.Duration    // default 24h (Alerts tab)
}

// Model is the Bubble Tea state. Update only assigns data delivered by the
// loader commands; no store queries run in Update or View.
type Model struct {
	reader    *store.Reader
	storePath string
	clock     func() time.Time
	interval  time.Duration
	window    time.Duration
	keys      keyMap

	width       int
	height      int
	activeTab   int
	prevTab     int
	helpVisible bool
	viewport    viewport.Model

	summary     summaryData
	network     networkData
	diagnostics diagnosticsData
	devices     devicesData
	usage       usageData
	alerts      alertsData

	loadingSummary     bool
	loadingNetwork     bool
	loadingDiagnostics bool
	loadingDevices     bool
	loadingUsage       bool
	loadingAlerts      bool

	lastRefresh time.Time
}

// NewModel validates opts, applies defaults and returns a model ready for
// tea.NewProgram.
func NewModel(opts Options) (Model, error) {
	if opts.Reader == nil {
		return Model{}, errors.New("tui: reader is required")
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = defaultTickInterval
	}
	window := opts.Window
	if window <= 0 {
		window = defaultAlertsWindow
	}
	m := Model{
		reader:    opts.Reader,
		storePath: opts.StorePath,
		clock:     clock,
		interval:  interval,
		window:    window,
		keys:      defaultKeys(),
		viewport:  viewport.New(80, 24),
		prevTab:   -1,
	}
	m.setViewportContent()
	return m, nil
}

// now returns the model clock in UTC, tolerating a nil clock in directly
// constructed test models.
func (m Model) now() time.Time {
	if m.clock == nil {
		return time.Now().UTC()
	}
	return m.clock().UTC()
}

// Init starts the first load and the refresh ticker.
func (m Model) Init() tea.Cmd {
	return tea.Batch(loadAllCmd(m), tickCmd(m.interval))
}

// Update applies messages: keys navigate, timer and data messages refresh.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.Help):
			m.helpVisible = !m.helpVisible
			return m, nil
		case key.Matches(msg, m.keys.Refresh):
			at := m.now()
			return m, func() tea.Msg { return refreshMsg{At: at} }
		case key.Matches(msg, m.keys.Tab):
			m.activeTab = (m.activeTab + 1) % tabCount
			m.setViewportContent()
			return m, nil
		case key.Matches(msg, m.keys.ShiftTab):
			m.activeTab = (m.activeTab - 1 + tabCount) % tabCount
			m.setViewportContent()
			return m, nil
		default:
			if idx, ok := m.keys.tabIndex(msg); ok {
				m.activeTab = idx
				m.setViewportContent()
				return m, nil
			}
			cmd := m.forwardToViewport(msg)
			return m, cmd
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resizeViewport()
		m.setViewportContent()
		return m, nil
	case tickMsg:
		m.lastRefresh = time.Time(msg).UTC()
		m.markLoading()
		return m, tea.Batch(loadAllCmd(m), tickCmd(m.interval))
	case refreshMsg:
		m.lastRefresh = msg.At.UTC()
		m.markLoading()
		return m, loadAllCmd(m)
	case summaryData:
		m.summary = msg
		m.loadingSummary = false
		m.setViewportContent()
		return m, nil
	case networkData:
		m.network = msg
		m.loadingNetwork = false
		m.setViewportContent()
		return m, nil
	case diagnosticsData:
		m.diagnostics = msg
		m.loadingDiagnostics = false
		m.setViewportContent()
		return m, nil
	case devicesData:
		m.devices = msg
		m.loadingDevices = false
		m.setViewportContent()
		return m, nil
	case usageData:
		m.usage = msg
		m.loadingUsage = false
		m.setViewportContent()
		return m, nil
	case alertsData:
		m.alerts = msg
		m.loadingAlerts = false
		m.setViewportContent()
		return m, nil
	}
	return m, nil
}

// forwardToViewport passes scrolling and other keys to the viewport.
func (m *Model) forwardToViewport(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return cmd
}

// resizeViewport fits the viewport between header and footer.
func (m *Model) resizeViewport() {
	w := m.width
	if w <= 0 {
		w = 80
	}
	h := m.height - headerLines - footerLines
	if h < 1 {
		h = 1
	}
	m.viewport.Width = w
	m.viewport.Height = h
}

// markLoading flags every tab as loading until its data message arrives.
func (m *Model) markLoading() {
	m.loadingSummary = true
	m.loadingNetwork = true
	m.loadingDiagnostics = true
	m.loadingDevices = true
	m.loadingUsage = true
	m.loadingAlerts = true
}

// anyLoading reports whether any loader is in flight.
func (m Model) anyLoading() bool {
	return m.loadingSummary || m.loadingNetwork || m.loadingDiagnostics ||
		m.loadingDevices || m.loadingUsage || m.loadingAlerts
}

// setViewportContent renders the active tab into the viewport. Scroll resets
// only when the tab changed, so refreshes keep the reading position.
func (m *Model) setViewportContent() {
	m.viewport.SetContent(m.activeTabContent())
	if m.activeTab != m.prevTab {
		m.viewport.GotoTop()
		m.prevTab = m.activeTab
	}
}

// activeTabContent dispatches to the active tab's renderer.
func (m Model) activeTabContent() string {
	switch m.activeTab {
	case tabNetwork:
		return renderNetwork(m)
	case tabDiagnostics:
		return renderDiagnostics(m)
	case tabDevices:
		return renderDevices(m)
	case tabUsage:
		return renderUsage(m)
	case tabAlerts:
		return renderAlerts(m)
	default:
		return renderSummary(m)
	}
}

// View renders header, body (or help overlay) and footer.
func (m Model) View() string {
	if m.helpVisible {
		return lipgloss.JoinVertical(lipgloss.Left,
			m.renderHeader(), renderHelp(), m.renderFooter())
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		m.renderHeader(), m.viewport.View(), m.renderFooter())
}

// renderHeader draws the title, the tab bar and the stale/fresh indicator.
func (m Model) renderHeader() string {
	var tabs []string
	for i, name := range tabNames {
		if i == m.activeTab {
			tabs = append(tabs, styleTabActive.Render(name))
		} else {
			tabs = append(tabs, styleTabInactive.Render(name))
		}
	}
	left := styleHeader.Render("dsrnet-sentinel") + "  " + strings.Join(tabs, "  ")
	right := "  ·  " + m.staleIndicator()

	// Prefer tabs + path + indicator, then tabs + indicator, then tabs alone.
	if m.storePath != "" && m.width > 0 {
		withPath := left + "  ·  " + styleTabInactive.Render(m.storePath) + right
		if lipgloss.Width(withPath) <= m.width {
			return withPath
		}
	}
	full := left + right
	if m.width > 0 && lipgloss.Width(full) > m.width {
		return left
	}
	return full
}

// staleIndicator renders the freshness of the newest stored sample.
func (m Model) staleIndicator() string {
	if m.summary.LastMetricAt.IsZero() {
		return styleStale.Render("no metrics yet")
	}
	now := m.now()
	age := cmdutil.FormatRelative(m.summary.LastMetricAt, now)
	if m.summary.Stale {
		return styleStale.Render("stale " + age)
	}
	return styleFresh.Render("fresh " + age)
}

// renderFooter draws the keybinding hint, prefixed while loading.
func (m Model) renderFooter() string {
	text := strings.Join(m.keys.ShortHelp(), " · ")
	if m.anyLoading() {
		text = "loading…  " + text
	}
	return styleFooter.Render(text)
}

// tickCmd schedules the next refresh tick after d.
func tickCmd(d time.Duration) tea.Cmd {
	if d <= 0 {
		d = defaultTickInterval
	}
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// loadAllCmd batches every tab loader; each runs in its own tea.Cmd goroutine.
func loadAllCmd(m Model) tea.Cmd {
	return tea.Batch(
		loadSummaryCmd(m),
		loadNetworkCmd(m),
		loadDiagnosticsCmd(m),
		loadDevicesCmd(m),
		loadUsageCmd(m),
		loadAlertsCmd(m),
	)
}

// loaderCtx returns a bounded context for one loader run.
func loaderCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), loaderTimeout)
}

func loadSummaryCmd(m Model) tea.Cmd {
	return func() tea.Msg {
		if m.reader == nil {
			return summaryData{Err: errors.New("tui: no reader")}
		}
		ctx, cancel := loaderCtx()
		defer cancel()
		return loadSummary(ctx, m.reader, m.now(), staleThreshold)
	}
}

func loadNetworkCmd(m Model) tea.Cmd {
	return func() tea.Msg {
		if m.reader == nil {
			return networkData{Err: errors.New("tui: no reader")}
		}
		ctx, cancel := loaderCtx()
		defer cancel()
		return loadNetwork(ctx, m.reader, m.now())
	}
}

func loadDiagnosticsCmd(m Model) tea.Cmd {
	return func() tea.Msg {
		if m.reader == nil {
			return diagnosticsData{Err: errors.New("tui: no reader")}
		}
		ctx, cancel := loaderCtx()
		defer cancel()
		return loadDiagnostics(ctx, m.reader, m.now())
	}
}

func loadDevicesCmd(m Model) tea.Cmd {
	return func() tea.Msg {
		if m.reader == nil {
			return devicesData{Err: errors.New("tui: no reader")}
		}
		ctx, cancel := loaderCtx()
		defer cancel()
		return loadDevices(ctx, m.reader, m.now())
	}
}

func loadUsageCmd(m Model) tea.Cmd {
	return func() tea.Msg {
		if m.reader == nil {
			return usageData{Err: errors.New("tui: no reader")}
		}
		ctx, cancel := loaderCtx()
		defer cancel()
		return loadUsage(ctx, m.reader, m.now())
	}
}

func loadAlertsCmd(m Model) tea.Cmd {
	return func() tea.Msg {
		if m.reader == nil {
			return alertsData{Err: errors.New("tui: no reader")}
		}
		ctx, cancel := loaderCtx()
		defer cancel()
		return loadAlerts(ctx, m.reader, m.now(), m.window)
	}
}
