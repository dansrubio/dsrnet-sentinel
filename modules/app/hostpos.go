// modules/app/hostpos.go
// HostPOS WiFi page core: service lifecycle, background refresh, notices and helpers.
// Used by window.go and the HostPOS WiFi page files; depends on hotspot, store, platform and gtkui.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

// hostposPage owns the shared HostPOS WiFi service, widgets and background refresh.
type hostposPage struct {
	a        *app
	ctx      context.Context
	cancel   context.CancelFunc
	stopped  atomic.Bool
	db       *store.Store
	svc      *hotspot.Service
	ready    bool
	busy     bool
	want     bool
	initErr  string
	lastKick time.Time

	notices []*gtkui.Label
	active  string

	snap    hotspot.Snapshot
	view    hostposView
	hasSnap bool

	dev        hpDevUI
	dash       hpDashUI
	wl         hpWhitelistUI
	bl         hpBlacklistUI
	cfg        hpConfigUI
	net        hpNetworkUI
	bw         hpBandwidthUI
	st         hpStatsUI
	ev         hpEventsUI
	diag       hpDiagUI
	conn       hpConnUI
	listsDirty bool
}

// hostposView carries the additional lists and historical series rendered with a snapshot.
type hostposView struct {
	whitelist    []hotspot.WhitelistEntry
	blacklist    []hotspot.BlacklistEntry
	reservations []hotspot.Reservation
	limits       []hotspot.DeviceLimitView
	events       []hotspot.Event
	traffic      hotspot.TrafficSeries
	realtime     hotspot.TrafficSeries
	connections  hotspot.ConnectionSeries
	consumption  []hotspot.DeviceConsumption
	availability hotspot.AvailabilityReport
	err          string
}

// sectionBox is a padded section container embedded in a HostPOS sidebar page.
func sectionBox() *gtkui.Box {
	box := gtkui.NewBox(true, 12)
	box.SetHExpand(true)
	box.SetVExpand(true)
	return box
}

// htr returns the Spanish or English text according to the application language.
func (a *app) htr(es, en string, args ...any) string {
	s := es
	if a.prefs.Language == langEN {
		s = en
	}
	if len(args) > 0 {
		s = fmt.Sprintf(s, args...)
	}
	return s
}

// isHostposPage reports whether name is one of the HostPOS sidebar pages.
func isHostposPage(name string) bool {
	switch name {
	case "hostpos-dashboard", "hostpos-devices", "hostpos-connections", "hostpos-access",
		"hostpos-config", "hostpos-traffic", "hostpos-registry":
		return true
	}
	return false
}

// ensureHostpos creates the shared HostPOS service on the first page build.
func (a *app) ensureHostpos() *hostposPage {
	if a.hp != nil {
		return a.hp
	}
	ctx, cancel := context.WithCancel(context.Background())
	hp := &hostposPage{a: a, ctx: ctx, cancel: cancel}
	a.hp = hp
	hp.start()
	return hp
}

// buildHostposPage builds one HostPOS sidebar page around its own title and notice.
func (a *app) buildHostposPage(name string, fill func(hp *hostposPage, root *gtkui.Box)) *gtkui.Box {
	hp := a.ensureHostpos()
	root := a.page(name)
	hp.buildNotice(root)
	fill(hp, root)
	return root
}

// buildHostposDashboard builds the HostPOS Dashboard page.
func (a *app) buildHostposDashboard() *gtkui.Box {
	return a.buildHostposPage("hostpos-dashboard", func(hp *hostposPage, root *gtkui.Box) {
		root.Append(hp.buildDashTab())
	})
}

// buildHostposDevices builds the HostPOS Devices page.
func (a *app) buildHostposDevices() *gtkui.Box {
	return a.buildHostposPage("hostpos-devices", func(hp *hostposPage, root *gtkui.Box) {
		root.Append(hp.buildDevicesTab())
	})
}

// buildHostposConnections builds the HostPOS Connections page.
func (a *app) buildHostposConnections() *gtkui.Box {
	return a.buildHostposPage("hostpos-connections", func(hp *hostposPage, root *gtkui.Box) {
		root.Append(hp.buildConnectionsTab())
	})
}

// buildHostposAccess builds the HostPOS Access Control page with both lists.
func (a *app) buildHostposAccess() *gtkui.Box {
	return a.buildHostposPage("hostpos-access", func(hp *hostposPage, root *gtkui.Box) {
		root.Append(hp.buildBlacklistTab())
		root.Append(hp.buildWhitelistTab())
	})
}

// buildHostposConfig builds the HostPOS WiFi and Network page.
func (a *app) buildHostposConfig() *gtkui.Box {
	return a.buildHostposPage("hostpos-config", func(hp *hostposPage, root *gtkui.Box) {
		root.Append(hp.buildConfigTab())
		root.Append(hp.buildNetworkTab())
	})
}

// buildHostposTraffic builds the HostPOS Speed, Traffic and Statistics page.
func (a *app) buildHostposTraffic() *gtkui.Box {
	return a.buildHostposPage("hostpos-traffic", func(hp *hostposPage, root *gtkui.Box) {
		root.Append(hp.buildBandwidthTab())
		root.Append(hp.buildStatsTab())
	})
}

// buildHostposRegistry builds the HostPOS Event Log and Diagnostics page.
func (a *app) buildHostposRegistry() *gtkui.Box {
	return a.buildHostposPage("hostpos-registry", func(hp *hostposPage, root *gtkui.Box) {
		root.Append(hp.buildEventsTab())
		root.Append(hp.buildDiagnosticsTab())
	})
}

// pageActivated selects a HostPOS sidebar page and refreshes its data.
func (hp *hostposPage) pageActivated(name string) {
	hp.active = name
	hp.listsDirty = true
	if hp.ready {
		hp.reloadSoon()
	}
}

// stopHostpos cancels background work and closes the hotspot database.
func (a *app) stopHostpos() {
	hp := a.hp
	if hp == nil {
		return
	}
	hp.stopped.Store(true)
	if hp.cancel != nil {
		hp.cancel()
	}
	if hp.db != nil {
		_ = hp.db.Close()
		hp.db = nil
	}
	a.hp = nil
}

// tickHostpos schedules periodic HostPOS WiFi refreshes while any HostPOS page is visible.
func (a *app) tickHostpos() {
	hp := a.hp
	if hp == nil || !isHostposPage(a.current) || a.paused || !a.prefs.AutoRefresh {
		return
	}
	if !hp.ready || hp.busy {
		if hp.ready {
			hp.want = true
		}
		return
	}
	if time.Since(hp.lastKick) < 2*time.Second {
		return
	}
	hp.lastKick = time.Now()
	hp.reload()
}

// start opens the hotspot database, builds the service and initialises it asynchronously.
func (hp *hostposPage) start() {
	dir := hp.a.dataDir
	if dir == "" {
		dir = filepath.Dir(hp.a.dbPath)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		hp.setNotice(hp.a.htr("No se pudo crear el directorio de datos: %v", "Could not create data directory: %v", err), "bad")
		return
	}
	db, err := store.Open(filepath.Join(dir, "hotspot.db"))
	if err != nil {
		hp.setNotice(hp.a.htr("No se pudo abrir la base de datos del hotspot: %v", "Could not open hotspot database: %v", err), "bad")
		return
	}
	repo, err := store.NewHotspotRepository(db)
	if err != nil {
		_ = db.Close()
		hp.setNotice(hp.a.htr("No se pudo preparar la persistencia del hotspot: %v", "Could not prepare hotspot persistence: %v", err), "bad")
		return
	}
	hp.db = db
	hp.svc = hotspot.NewService(repo, platform.NewHotspotOS(), hp.a.prov.NetCounters, time.Now)
	hp.reload()
	go func() {
		ctx, cancel := context.WithTimeout(hp.ctx, 12*time.Second)
		defer cancel()
		err := hp.svc.Initialize(ctx)
		gtkui.IdleAdd(func() {
			if hp.stopped.Load() || hp.a.hp != hp {
				return
			}
			if err != nil {
				hp.initErr = err.Error()
				hp.setNotice(hp.a.htr("Error al inicializar HostPOS WiFi: %v", "Failed to initialise HostPOS WiFi: %v", err), "bad")
				return
			}
			hp.ready = true
			hp.listsDirty = true
			hp.reload()
		})
	}()
}

// reload runs one asynchronous snapshot refresh plus the lists needed by the page.
func (hp *hostposPage) reload() {
	if hp.stopped.Load() || hp.busy || hp.svc == nil || !hp.ready {
		return
	}
	hp.busy = true
	hp.lastKick = time.Now()
	req := hp.captureRequest()
	go func() {
		ctx, cancel := context.WithTimeout(hp.ctx, 8*time.Second)
		defer cancel()
		snap := hp.svc.Refresh(ctx)
		view := hp.collect(ctx, snap, req)
		gtkui.IdleAdd(func() {
			if hp.stopped.Load() || hp.a.hp != hp {
				return
			}
			hp.busy = false
			hp.snap = snap
			hp.view = view
			hp.hasSnap = true
			hp.apply()
			if hp.want {
				hp.want = false
				hp.reload()
			}
		})
	}()
}

// reloadSoon requests another refresh, guarding against concurrent reloads.
func (hp *hostposPage) reloadSoon() {
	if hp.busy {
		hp.want = true
		return
	}
	hp.reload()
}

// collect loads the persisted lists and selected statistics in the worker goroutine.
func (hp *hostposPage) collect(ctx context.Context, snap hotspot.Snapshot, req hpRequest) hostposView {
	var v hostposView
	if hp.svc == nil || snap.Err != "" && snap.Caps.OS == "" {
		return v
	}
	var firstErr error
	keep := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	v.whitelist, _ = hp.svc.Whitelist.List(ctx)
	v.blacklist, _ = hp.svc.Blacklist.List(ctx, true)
	v.reservations, _ = hp.svc.DHCP.Reservations(ctx)
	v.limits = hotspot.LimitsWithUsage(snap.Config.Bandwidth, snap.Usage)
	keep(hp.collectRequested(ctx, req, &v))
	if firstErr != nil {
		v.err = firstErr.Error()
	}
	return v
}

// apply renders a new snapshot on the GTK thread.
func (hp *hostposPage) apply() {
	if !hp.hasSnap {
		return
	}
	hp.applyDashboard()
	hp.applyDevices()
	hp.applyConnections()
	hp.applyWhitelist()
	hp.applyBlacklist()
	hp.applyConfig()
	hp.applyNetwork()
	hp.applyBandwidth()
	hp.applyStats()
	hp.applyEvents()
	hp.applyDiagnostics()
}

// buildNotice creates a shared status/notice label below a HostPOS page title.
func (hp *hostposPage) buildNotice(root *gtkui.Box) {
	label := newWrapLabel(hp.a.htr("Preparando HostPOS WiFi…", "Preparing HostPOS WiFi…"), "dim")
	hp.notices = append(hp.notices, label)
	root.Append(label)
}

// setNotice updates every HostPOS notice label; class is dim, ok or bad.
func (hp *hostposPage) setNotice(text, class string) {
	if class == "" {
		class = "dim"
	}
	for _, label := range hp.notices {
		label.SetText(text)
		label.RemoveCSSClass("dim")
		label.RemoveCSSClass("ok")
		label.RemoveCSSClass("bad")
		label.AddCSSClass(class)
	}
}

// run executes a service action in the background with a timeout.
func (hp *hostposPage) run(okMsg string, fn func(ctx context.Context) error) {
	if hp.svc == nil {
		hp.setNotice(hp.a.htr("El servicio aún no está disponible.", "The service is not ready yet."), "bad")
		return
	}
	hp.setNotice(hp.a.htr("Procesando…", "Working…"), "dim")
	go func() {
		ctx, cancel := context.WithTimeout(hp.ctx, 15*time.Second)
		defer cancel()
		err := fn(ctx)
		gtkui.IdleAdd(func() {
			if hp.stopped.Load() || hp.a.hp != hp {
				return
			}
			if err != nil {
				hp.setNotice(hp.a.htr("No se pudo completar la operación: %v", "The operation could not be completed: %v", err), "bad")
			} else if okMsg != "" {
				hp.setNotice(okMsg, "ok")
			}
			hp.listsDirty = true
			hp.reloadSoon()
		})
	}()
}

// confirmButton creates a two-step confirmation button for destructive actions.
func (hp *hostposPage) confirmButton(label string, onConfirm func()) *gtkui.Button {
	btn := gtkui.NewButtonWithLabel(label)
	armed := false
	btn.ConnectClicked(func() {
		if !armed {
			armed = true
			btn.SetLabel(hp.a.htr("¿Confirmar?", "Confirm?"))
			hp.setNotice(hp.a.htr("Pulsa de nuevo para confirmar la acción.", "Click again to confirm the action."), "dim")
			return
		}
		armed = false
		btn.SetLabel(label)
		onConfirm()
	})
	return btn
}

// cfgCopy returns the current persisted configuration from the snapshot.
func (hp *hostposPage) cfgCopy() hotspot.Config {
	cfg := hp.snap.Config
	if cfg.Bandwidth.Limits == nil {
		cfg.Bandwidth.Limits = map[string]hotspot.DeviceLimit{}
	}
	return cfg
}

// selectedAdapter returns the adapter selected in the configuration form or snapshot.
func (hp *hostposPage) selectedAdapter() (hotspot.Adapter, bool) {
	caps := hp.snap.Caps
	name := hp.snap.Config.Adapter
	if hp.cfg.adapterDrop != nil {
		if idx := hp.cfg.adapterDrop.Selected(); idx >= 0 && idx < len(hp.cfg.adapterVals) {
			name = hp.cfg.adapterVals[idx]
		}
	}
	if a, ok := caps.AdapterByName(name); ok {
		return a, true
	}
	return caps.Selected()
}

// formatBytes renders a byte count in human units.
func (hp *hostposPage) formatBytes(n uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

// formatRate renders bytes-per-second as B/s, KB/s or MB/s.
func (hp *hostposPage) formatRate(bps float64) string {
	if bps < 0 || bps != bps {
		bps = 0
	}
	switch {
	case bps >= 1024*1024:
		return fmt.Sprintf("%.2f MB/s", bps/(1024*1024))
	case bps >= 1024:
		return fmt.Sprintf("%.1f KB/s", bps/1024)
	}
	return fmt.Sprintf("%.0f B/s", bps)
}

// formatDuration renders seconds as a compact human duration.
func (hp *hostposPage) formatDuration(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %02dh %02dm", d, h, m)
	case h > 0:
		return fmt.Sprintf("%dh %02dm %02ds", h, m, s)
	case m > 0:
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

// stateLabel translates a capability state to text.
func (hp *hostposPage) stateLabel(f hotspot.Feature) string {
	switch f.State {
	case hotspot.StateAvailable:
		return hp.a.htr("Disponible", "Available")
	case hotspot.StateUnsupported:
		return hp.a.htr("No soportado", "Unsupported")
	case hotspot.StateNeedsPermissions:
		return hp.a.htr("Requiere permisos", "Needs permissions")
	case hotspot.StateNeedsConfig:
		return hp.a.htr("Requiere configuración", "Needs configuration")
	default:
		return hp.a.htr("No disponible temporalmente", "Temporarily unavailable")
	}
}

// featureClass maps a capability state to a CSS class.
func featureClass(f hotspot.Feature) string {
	if f.Available() {
		return "ok"
	}
	switch f.State {
	case hotspot.StateNeedsPermissions, hotspot.StateNeedsConfig:
		return "accent"
	}
	return "bad"
}

// trimPreview truncates a string for compact display.
func trimPreview(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// parseOptionalInt parses an integer field, returning an error message on failure.
func parseOptionalInt(label, raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	var n int
	if _, err := fmt.Sscanf(raw, "%d", &n); err != nil {
		return 0, fmt.Errorf("%s: %w", label, hotspot.ErrInvalid)
	}
	return n, nil
}

// setLabelText updates a label when non-nil.
func setLabelText(l *gtkui.Label, text string) {
	if l != nil {
		l.SetText(text)
	}
}
