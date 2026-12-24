// modules/app/hostpos_devices.go
// Devices, Whitelist and Blacklist tabs of HostPOS WiFi.
// Used by hostpos.go; depends on gtkui, hotspot and the shared section helpers.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

type hpDevRow struct {
	box       *gtkui.Box
	title     *gtkui.Label
	sub       *gtkui.Label
	metrics   *gtkui.Label
	auth      *gtkui.Label
	pingLbl   *gtkui.Label
	detailLbl *gtkui.Label
	signalBar *gtkui.ProgressBar
	editBox   *gtkui.Box
	blockBox  *gtkui.Box
	editEntry *gtkui.Entry
	reason    *gtkui.Entry
	mac       string
	dev       hotspot.Device
	showInfo  bool
	showEdit  bool
	showBlock bool
}

type hpDevUI struct {
	search    *gtkui.Entry
	stateDrop *gtkui.DropDown
	sortDrop  *gtkui.DropDown
	summary   *gtkui.Label
	list      *gtkui.Box
	empty     *gtkui.Label
	rows      map[string]*hpDevRow
	order     string
	query     string
	stateVals []string
	sortVals  []string
}

var devStateVals = []string{"all", "connected", "disconnected", "authorized", "blocked", "whitelisted"}
var devSortVals = []string{"consumption", "time", "speed", "name", "mac"}

// buildDevicesTab constructs the Devices section.
func (hp *hostposPage) buildDevicesTab() *gtkui.Box {
	box := sectionBox()
	box.SetMarginTop(0)
	box.SetMarginStart(0)
	box.SetMarginEnd(0)
	box.SetMarginBottom(0)

	hp.dev.search = gtkui.NewEntry("")
	hp.dev.search.SetPlaceholder(hp.a.htr("Buscar por nombre, MAC, IP o etiqueta…", "Search by name, MAC, IP or label…"))
	hp.dev.search.ConnectChanged(func() {
		hp.dev.query = hp.dev.search.GetText()
		hp.applyDevices()
	})
	hp.dev.stateDrop = gtkui.NewDropDown([]string{
		hp.a.htr("Todos", "All"),
		hp.a.htr("Conectados", "Connected"),
		hp.a.htr("Desconectados", "Disconnected"),
		hp.a.htr("Autorizados", "Authorized"),
		hp.a.htr("Bloqueados", "Blocked"),
		hp.a.htr("En Whitelist", "Whitelisted"),
	})
	hp.dev.stateDrop.ConnectSelected(func() { hp.applyDevices() })
	hp.dev.sortDrop = gtkui.NewDropDown([]string{
		hp.a.htr("Ordenar: consumo", "Sort: usage"),
		hp.a.htr("Ordenar: tiempo conectado", "Sort: connection time"),
		hp.a.htr("Ordenar: velocidad", "Sort: speed"),
		hp.a.htr("Ordenar: nombre", "Sort: name"),
		hp.a.htr("Ordenar: MAC", "Sort: MAC"),
	})
	hp.dev.sortDrop.ConnectSelected(func() { hp.applyDevices() })
	box.Append(searchToolbar(hp.dev.search, hp.dev.stateDrop, hp.dev.sortDrop))

	hp.dev.summary = newWrapLabel(hp.a.htr("Esperando datos…", "Waiting for data…"), "dim")
	box.Append(hp.dev.summary)
	hp.dev.empty = newWrapLabel(hp.a.htr("No hay dispositivos que coincidan con el filtro.", "No devices match the filter."), "dim")
	hp.dev.list = gtkui.NewBox(true, 10)
	box.Append(hp.dev.list)
	box.Append(hp.dev.empty)
	hp.dev.rows = map[string]*hpDevRow{}
	return box
}

func (hp *hostposPage) devFilter() hotspot.DeviceFilter {
	f := hotspot.DeviceFilter{Query: hp.dev.query, State: "all", SortBy: "consumption"}
	if hp.dev.stateDrop != nil {
		if i := hp.dev.stateDrop.Selected(); i >= 0 && i < len(devStateVals) {
			f.State = devStateVals[i]
		}
	}
	if hp.dev.sortDrop != nil {
		if i := hp.dev.sortDrop.Selected(); i >= 0 && i < len(devSortVals) {
			f.SortBy = devSortVals[i]
		}
	}
	return f
}

// applyDevices updates existing device rows and reorders them.
func (hp *hostposPage) applyDevices() {
	if hp.dev.list == nil || !hp.hasSnap {
		return
	}
	s := hp.snap
	f := hp.devFilter()
	devs := hotspot.FilterDevices(s.Devices, f)
	rows := make([]*hpDevRow, 0, len(devs))
	order := make([]string, 0, len(devs))
	for _, d := range devs {
		row := hp.dev.rows[d.MAC]
		if row == nil {
			row = hp.newDevRow(d.MAC)
			hp.dev.rows[d.MAC] = row
		}
		row.mac = d.MAC
		row.dev = d
		hp.updateDevRow(row, s.Config)
		rows = append(rows, row)
		order = append(order, d.MAC)
	}
	key := strings.Join(order, ",")
	if key != hp.dev.order {
		for _, m := range hp.dev.list.Children() {
			hp.dev.list.Remove(m)
		}
		for _, r := range rows {
			hp.dev.list.Append(r.box)
		}
		hp.dev.order = key
	}
	hp.dev.empty.SetVisible(len(rows) == 0)
	for _, r := range hp.dev.rows {
		if !containsString(order, r.mac) {
			r.box.SetVisible(false)
		} else {
			r.box.SetVisible(true)
		}
	}
	connected, total := 0, len(s.Devices)
	for _, d := range s.Devices {
		if d.Connected {
			connected++
		}
	}
	hp.dev.summary.SetText(hp.a.htr(
		"%d de %d dispositivos visibles · %d conectados · %d bloqueados activos · %d en Whitelist",
		"%d of %d devices shown · %d connected · %d active blocks · %d in Whitelist",
		len(rows), total, connected, countActiveBlocks(hp.view.blacklist), len(hp.view.whitelist)))
}

func countActiveBlocks(entries []hotspot.BlacklistEntry) int {
	n := 0
	for _, e := range entries {
		if e.Active {
			n++
		}
	}
	return n
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func (hp *hostposPage) newDevRow(mac string) *hpDevRow {
	row := &hpDevRow{mac: mac}
	row.box = card()
	head := gtkui.NewBox(false, 8)
	row.title = newLabel("—", "row-title")
	row.title.SetHExpand(true)
	head.Append(row.title)
	row.signalBar = gtkui.NewProgressBar()
	row.signalBar.SetSizeRequest(110, -1)
	row.signalBar.SetShowText(false)
	head.Append(row.signalBar)
	row.box.Append(head)
	row.sub = newWrapLabel("—", "dim")
	row.box.Append(row.sub)
	row.metrics = newWrapLabel("—", "compact")
	row.box.Append(row.metrics)
	row.auth = newWrapLabel("—", "accent")
	row.box.Append(row.auth)

	actions := gtkui.NewFlowBox()
	actions.Append(hp.confirmButton(hp.a.htr("Expulsar", "Kick"), func() {
		cfg := hp.cfgCopy()
		dev := row.dev
		hp.run(hp.a.htr("Dispositivo expulsado: %s", "Device kicked: %s", dev.MAC), func(ctx context.Context) error {
			return hp.svc.Hotspot.KickDevice(ctx, cfg, dev)
		})
	}))
	blockBtn := gtkui.NewButtonWithLabel(hp.a.htr("Bloquear", "Block"))
	blockBtn.SetTooltipText(hp.a.htr("Bloqueo permanente: lo desconecta y lo añade a la Blacklist.",
		"Permanent block: disconnects it and adds it to the Blacklist."))
	blockBtn.ConnectClicked(func() {
		row.showBlock = !row.showBlock
		row.blockBox.SetVisible(row.showBlock)
		if row.showBlock && row.reason != nil {
			row.reason.GrabFocus()
		}
	})
	actions.Append(blockBtn)
	pingBtn := gtkui.NewButtonWithLabel(hp.a.htr("Ping", "Ping"))
	pingBtn.ConnectClicked(func() { hp.pingRow(row) })
	actions.Append(pingBtn)
	labelBtn := gtkui.NewButtonWithLabel(hp.a.htr("Etiqueta", "Label"))
	labelBtn.ConnectClicked(func() {
		row.showEdit = !row.showEdit
		row.editBox.SetVisible(row.showEdit)
		if row.showEdit && row.editEntry != nil {
			row.editEntry.SetText(row.dev.Label)
			row.editEntry.GrabFocus()
		}
	})
	actions.Append(labelBtn)
	detBtn := gtkui.NewButtonWithLabel(hp.a.htr("Detalles", "Details"))
	detBtn.ConnectClicked(func() {
		row.showInfo = !row.showInfo
		row.detailLbl.SetVisible(row.showInfo)
	})
	actions.Append(detBtn)
	row.box.Append(actions)

	row.pingLbl = newWrapLabel("", "dim")
	row.box.Append(row.pingLbl)

	// Inline label editor.
	row.editBox = gtkui.NewBox(false, 8)
	row.editEntry = gtkui.NewEntry("")
	row.editEntry.SetPlaceholder(hp.a.htr("Etiqueta personalizada (máx. 48)", "Custom label (max 48)"))
	row.editBox.Append(row.editEntry)
	saveLabel := gtkui.NewButtonWithLabel(hp.a.htr("Guardar etiqueta", "Save label"))
	saveLabel.ConnectClicked(func() {
		dev := row.dev
		label := row.editEntry.GetText()
		hp.run(hp.a.htr("Etiqueta guardada para %s.", "Label saved for %s.", dev.MAC), func(ctx context.Context) error {
			return hp.svc.Devices.SetLabel(ctx, dev.MAC, label)
		})
	})
	row.editBox.Append(saveLabel)
	clearLabel := gtkui.NewButtonWithLabel(hp.a.htr("Quitar etiqueta", "Clear label"))
	clearLabel.ConnectClicked(func() {
		dev := row.dev
		hp.run(hp.a.htr("Etiqueta eliminada para %s.", "Label removed for %s.", dev.MAC), func(ctx context.Context) error {
			return hp.svc.Devices.SetLabel(ctx, dev.MAC, "")
		})
	})
	row.editBox.Append(clearLabel)
	row.editBox.SetVisible(false)
	row.box.Append(row.editBox)

	// Inline permanent block confirmation with reason.
	row.blockBox = gtkui.NewBox(false, 8)
	row.reason = gtkui.NewEntry("")
	row.reason.SetPlaceholder(hp.a.htr("Motivo del bloqueo (opcional)", "Block reason (optional)"))
	row.blockBox.Append(row.reason)
	confirmBlock := gtkui.NewButtonWithLabel(hp.a.htr("Confirmar bloqueo permanente", "Confirm permanent block"))
	confirmBlock.ConnectClicked(func() {
		cfg := hp.cfgCopy()
		dev := row.dev
		reason := row.reason.GetText()
		row.showBlock = false
		row.blockBox.SetVisible(false)
		hp.run(hp.a.htr("Dispositivo bloqueado permanentemente: %s", "Device permanently blocked: %s", dev.MAC),
			func(ctx context.Context) error {
				return hp.svc.Hotspot.BlockDevice(ctx, cfg, dev, reason)
			})
	})
	row.blockBox.Append(confirmBlock)
	cancelBlock := gtkui.NewButtonWithLabel(hp.a.htr("Cancelar", "Cancel"))
	cancelBlock.ConnectClicked(func() {
		row.showBlock = false
		row.blockBox.SetVisible(false)
	})
	row.blockBox.Append(cancelBlock)
	row.blockBox.SetVisible(false)
	row.box.Append(row.blockBox)

	row.detailLbl = newWrapLabel("", "dim compact")
	row.detailLbl.SetSelectable(true)
	row.detailLbl.SetVisible(false)
	row.box.Append(row.detailLbl)
	return row
}

// updateDevRow refreshes the text and widgets of one existing device row.
func (hp *hostposPage) updateDevRow(row *hpDevRow, cfg hotspot.Config) {
	d := row.dev
	name := d.Name
	if d.Label != "" {
		name = d.Label + " · " + d.Name
	}
	row.title.SetText(name)
	subParts := []string{"MAC " + d.MAC}
	if d.IP != "" {
		subParts = append(subParts, "IP "+d.IP)
	}
	if d.Hostname != "" {
		subParts = append(subParts, "Hostname "+d.Hostname)
	}
	if d.Vendor != "" {
		subParts = append(subParts, d.Vendor)
	}
	if d.OSType != "" {
		subParts = append(subParts, d.OSType+" ("+hp.a.htr("estimado", "estimated")+")")
	}
	row.sub.SetText(strings.Join(subParts, " · "))

	stateTxt := hp.a.htr("Desconectado", "Disconnected")
	if d.Connected {
		stateTxt = hp.a.htr("Conectado", "Connected")
	}
	authTxt := hp.a.htr("Sin autorizar", "Unauthorized")
	if d.Blocked {
		authTxt = hp.a.htr("Bloqueado", "Blocked")
	} else if d.Whitelisted {
		authTxt = hp.a.htr("En Whitelist", "Whitelisted")
	} else if d.Authorized {
		authTxt = hp.a.htr("Autorizado", "Authorized")
	}
	sigTxt := hp.a.htr("RSSI no disponible", "RSSI not available")
	if d.HasSignal {
		sigTxt = fmt.Sprintf("RSSI %d dBm (%d%%)", d.SignalDBM, d.SignalQuality)
		row.signalBar.SetFraction(float64(d.SignalQuality) / 100.0)
		row.signalBar.SetVisible(true)
	} else {
		row.signalBar.SetFraction(0)
		row.signalBar.SetVisible(false)
	}
	bandTxt := ""
	if d.Band != "" {
		bandTxt = hp.bandLabel(d.Band)
		if d.Channel > 0 {
			bandTxt += fmt.Sprintf(" · %s %d", hp.a.htr("canal", "channel"), d.Channel)
		}
	}
	connTxt := hp.a.htr("sin conexión", "not connected")
	if d.Connected && !d.ConnectedSince.IsZero() {
		connTxt = hp.a.htr("%s conectado", "%s connected", hp.formatDuration(int64(time.Since(d.ConnectedSince).Seconds())))
	}
	row.metrics.SetText(hp.a.htr(
		"↓ %s · ↑ %s · Consumo %s (hoy %s / mes %s) · %s · %s",
		"↓ %s · ↑ %s · Usage %s (today %s / month %s) · %s · %s",
		hp.formatRate(d.DownloadBPS), hp.formatRate(d.UploadBPS), hp.formatBytes(d.TotalBytes),
		hp.formatBytes(d.TodayBytes), hp.formatBytes(d.MonthBytes), connTxt, sigTxt))
	txt := fmt.Sprintf("%s · %s", stateTxt, authTxt)
	if bandTxt != "" {
		txt += " · " + bandTxt
	}
	if d.DenyReason != "" {
		txt += " · " + d.DenyReason
	}
	if d.Connected {
		txt += fmt.Sprintf(" · inactivo %s", hp.formatDuration(d.InactiveMS/1000))
	}
	row.auth.SetText(txt)
	row.detailLbl.SetText(hp.deviceDetails(d))

	// Keep inline label editor in sync only when it is closed.
	if !row.showEdit && row.editEntry != nil {
		row.editEntry.SetText(d.Label)
	}
}

func (hp *hostposPage) deviceDetails(d hotspot.Device) string {
	first, last, since := "—", "—", "—"
	if !d.FirstSeen.IsZero() {
		first = d.FirstSeen.Local().Format("2006-01-02 15:04:05")
	}
	if !d.LastSeen.IsZero() {
		last = d.LastSeen.Local().Format("2006-01-02 15:04:05")
	}
	if d.Connected && !d.ConnectedSince.IsZero() {
		since = fmt.Sprintf("%s (%s)", d.ConnectedSince.Local().Format("2006-01-02 15:04:05"),
			hp.formatDuration(int64(time.Since(d.ConnectedSince).Seconds())))
	}
	val := func(v string, ok bool) string {
		if !ok || v == "" {
			return "—"
		}
		return v
	}
	return hp.a.htr(
		"Nombre: %s\nEtiqueta: %s\nMAC: %s\nIP: %s\nHostname: %s\nFabricante (OUI): %s\nTipo/SO: %s\n"+
			"Estado: conectado=%v · autorizado=%v · bloqueado=%v · whitelist=%v\nConectado desde: %s\n"+
			"Primera/última vez: %s / %s\nSeñal: %s\nBanda: %s · canal %s · %d MHz\n"+
			"Velocidad: ↓ %s · ↑ %s\nSesión: ↓ %s · ↑ %s\nPersistente: total %s · hoy %s · mes %s\nOrigen: %s",
		"Name: %s\nLabel: %s\nMAC: %s\nIP: %s\nHostname: %s\nVendor (OUI): %s\nType/OS: %s\n"+
			"State: connected=%v · authorized=%v · blocked=%v · whitelisted=%v\nConnected since: %s\n"+
			"First/last seen: %s / %s\nSignal: %s\nBand: %s · channel %s · %d MHz\n"+
			"Speed: ↓ %s · ↑ %s\nSession: ↓ %s · ↑ %s\nPersistent: total %s · today %s · month %s\nSource: %s",
		d.Name, val(d.Label, true), d.MAC, val(d.IP, true), val(d.Hostname, true), val(d.Vendor, true),
		val(d.OSType, true), d.Connected, d.Authorized, d.Blocked, d.Whitelisted, since, first, last,
		func() string {
			if d.HasSignal {
				return fmt.Sprintf("%d dBm (%d%%)", d.SignalDBM, d.SignalQuality)
			}
			return "no disponible"
		}(), val(d.Band, true), fmt.Sprintf("%d", d.Channel), d.FrequencyMHz,
		hp.formatRate(d.DownloadBPS), hp.formatRate(d.UploadBPS),
		hp.formatBytes(d.DownloadBytes), hp.formatBytes(d.UploadBytes),
		hp.formatBytes(d.TotalBytes), hp.formatBytes(d.TodayBytes), hp.formatBytes(d.MonthBytes), val(d.Source, true))
}

// pingRow runs an ICMP ping in the background without blocking the UI.
func (hp *hostposPage) pingRow(row *hpDevRow) {
	if row.dev.IP == "" {
		row.pingLbl.SetText(hp.a.htr("Sin dirección IP conocida para este dispositivo.", "No known IP address for this device."))
		return
	}
	if hp.a.prov.ICMP == nil {
		row.pingLbl.SetText(hp.a.htr("ICMP no está disponible en este sistema.", "ICMP is not available on this system."))
		return
	}
	row.pingLbl.SetText(hp.a.htr("Haciendo ping a %s…", "Pinging %s…", row.dev.IP))
	ip := row.dev.IP
	rowRef := row
	go func() {
		ctx, cancel := context.WithTimeout(hp.ctx, 10*time.Second)
		defer cancel()
		res := hp.svc.Devices.Ping(ctx, hp.a.prov.ICMP, ip)
		gtkui.IdleAdd(func() {
			if hp.stopped.Load() || hp.a.hp != hp {
				return
			}
			if res.OK {
				rowRef.pingLbl.SetText(hp.a.htr(
					"Ping OK a %s: %d/%d respuestas · pérdida %.0f%% · mín/med/máx %.1f/%.1f/%.1f ms",
					"Ping OK to %s: %d/%d replies · loss %.0f%% · min/avg/max %.1f/%.1f/%.1f ms",
					res.Target, res.Received, res.Sent, res.LossPercent, res.MinMS, res.MeanMS, res.MaxMS))
			} else if res.Error != "" {
				rowRef.pingLbl.SetText(hp.a.htr("Ping fallido a %s: %s", "Ping failed to %s: %s", res.Target, res.Error))
			} else {
				rowRef.pingLbl.SetText(hp.a.htr(
					"Ping sin respuesta a %s: %d/%d · pérdida %.0f%%",
					"No reply from %s: %d/%d · loss %.0f%%", res.Target, res.Received, res.Sent, res.LossPercent))
			}
		})
	}()
}

// --- Whitelist -------------------------------------------------------------

type hpWhitelistUI struct {
	on         *gtkui.CheckButton
	state      *gtkui.Label
	warnBox    *gtkui.Box
	warnText   *gtkui.Label
	okBtn      *gtkui.Button
	macEntry   *gtkui.Entry
	nameEntry  *gtkui.Entry
	labelEntry *gtkui.Entry
	fromDrop   *gtkui.DropDown
	fromVals   []string
	search     *gtkui.Entry
	query      string
	count      *gtkui.Label
	list       *gtkui.Box
	empty      *gtkui.Label
	pathEntry  *gtkui.Entry
	fromLabels []string
	sig        string
	applying   bool
}

// buildWhitelistTab constructs the Whitelist section.
func (hp *hostposPage) buildWhitelistTab() *gtkui.Box {
	box := sectionBox()
	box.SetMarginTop(0)
	box.SetMarginStart(0)
	box.SetMarginEnd(0)
	box.SetMarginBottom(0)

	card1 := titledCard(hp.a.htr("Control de acceso Whitelist", "Whitelist access control"))
	top := gtkui.NewBox(false, 10)
	hp.wl.on = gtkui.NewCheckButtonWithLabel(hp.a.htr("Activar Whitelist (solo dispositivos registrados)",
		"Enable Whitelist (registered devices only)"))
	hp.wl.on.ConnectToggled(func() { hp.whitelistToggled() })
	top.Append(hp.wl.on)
	hp.wl.state = newLabel("—", "accent")
	top.Append(hp.wl.state)
	card1.Append(top)
	card1.Append(newWrapLabel(hp.a.htr(
		"Si está desactivada se aplican las reglas normales de autenticación. Si está activada, solo los dispositivos "+
			"registrados pueden conectarse. La Blacklist siempre tiene prioridad.",
		"When off, normal authentication rules apply. When on, only registered devices may connect. "+
			"The Blacklist always takes priority."), "dim"))
	hp.wl.warnBox = gtkui.NewBox(true, 6)
	hp.wl.warnBox.AddCSSClass("error-card")
	hp.wl.warnText = newWrapLabel(hp.a.htr(
		"Advertencia: al activar la Whitelist, todos los dispositivos que no estén registrados perderán el acceso "+
			"y serán desconectados.",
		"Warning: enabling the Whitelist will make every unregistered device lose access and be disconnected."), "bad")
	hp.wl.warnBox.Append(hp.wl.warnText)
	warnRow := gtkui.NewFlowBox()
	hp.wl.okBtn = gtkui.NewButtonWithLabel(hp.a.htr("Activar Whitelist", "Enable Whitelist"))
	hp.wl.okBtn.ConnectClicked(func() {
		hp.wl.warnBox.SetVisible(false)
		hp.setWhitelistEnabled(true)
	})
	warnRow.Append(hp.wl.okBtn)
	cancel := gtkui.NewButtonWithLabel(hp.a.htr("Cancelar", "Cancel"))
	cancel.ConnectClicked(func() { hp.wl.warnBox.SetVisible(false) })
	warnRow.Append(cancel)
	hp.wl.warnBox.Append(warnRow)
	hp.wl.warnBox.SetVisible(false)
	card1.Append(hp.wl.warnBox)
	box.Append(card1)

	addCard := titledCard(hp.a.htr("Añadir dispositivo autorizado", "Add authorised device"))
	form := gtkui.NewFlowBox()
	hp.wl.macEntry = gtkui.NewEntry("")
	hp.wl.macEntry.SetPlaceholder(hp.a.htr("Dirección MAC (AA:BB:CC:DD:EE:FF)", "MAC address (AA:BB:CC:DD:EE:FF)"))
	hp.wl.macEntry.SetSizeRequest(250, -1)
	form.Append(hp.wl.macEntry)
	hp.wl.nameEntry = gtkui.NewEntry("")
	hp.wl.nameEntry.SetPlaceholder(hp.a.htr("Nombre del dispositivo", "Device name"))
	hp.wl.nameEntry.SetSizeRequest(200, -1)
	form.Append(hp.wl.nameEntry)
	hp.wl.labelEntry = gtkui.NewEntry("")
	hp.wl.labelEntry.SetPlaceholder(hp.a.htr("Etiqueta (opcional)", "Label (optional)"))
	hp.wl.labelEntry.SetSizeRequest(170, -1)
	form.Append(hp.wl.labelEntry)
	addBtn := gtkui.NewButtonWithLabel(hp.a.htr("Añadir a Whitelist", "Add to Whitelist"))
	addBtn.ConnectClicked(func() {
		entry := hotspot.WhitelistEntry{
			MAC: hp.wl.macEntry.GetText(), Name: hp.wl.nameEntry.GetText(), Label: hp.wl.labelEntry.GetText(),
		}
		hp.wl.macEntry.SetText("")
		hp.wl.nameEntry.SetText("")
		hp.wl.labelEntry.SetText("")
		hp.run(hp.a.htr("Dispositivo añadido a la Whitelist.", "Device added to the Whitelist."), func(ctx context.Context) error {
			return hp.svc.Whitelist.Add(ctx, entry)
		})
	})
	form.Append(addBtn)
	addCard.Append(form)
	fromRow := gtkui.NewBox(false, 8)
	hp.wl.fromDrop = gtkui.NewDropDown([]string{hp.a.htr("— conexiones actuales —", "— current connections —")})
	hp.wl.fromDrop.SetHExpand(true)
	fromRow.Append(hp.wl.fromDrop)
	addFrom := gtkui.NewButtonWithLabel(hp.a.htr("Añadir conectado", "Add connected"))
	addFrom.ConnectClicked(func() { hp.whitelistAddFromConnected() })
	fromRow.Append(addFrom)
	addCard.Append(fromRow)
	box.Append(addCard)

	listCard := titledCard(hp.a.htr("Dispositivos autorizados", "Authorised devices"))
	hp.wl.search = gtkui.NewEntry("")
	hp.wl.search.SetPlaceholder(hp.a.htr("Buscar por nombre, etiqueta o MAC…", "Search by name, label or MAC…"))
	hp.wl.search.ConnectChanged(func() {
		hp.wl.query = hp.wl.search.GetText()
		hp.applyWhitelist()
	})
	hp.wl.count = newWrapLabel("", "dim")
	listCard.Append(searchToolbar(hp.wl.search))
	listCard.Append(hp.wl.count)
	hp.wl.list = gtkui.NewBox(true, 8)
	hp.wl.empty = newWrapLabel(hp.a.htr("No hay dispositivos en la Whitelist.", "The Whitelist is empty."), "dim")
	listCard.Append(hp.wl.list)
	listCard.Append(hp.wl.empty)
	ioRow := gtkui.NewBox(false, 8)
	hp.wl.pathEntry = gtkui.NewEntry("")
	hp.wl.pathEntry.SetPlaceholder(hp.a.htr("Ruta del archivo JSON (vacío = datos de HostPOS)",
		"JSON file path (empty = HostPOS data folder)"))
	hp.wl.pathEntry.SetHExpand(true)
	ioRow.Append(hp.wl.pathEntry)
	impBtn := gtkui.NewButtonWithLabel(hp.a.htr("Importar", "Import"))
	impBtn.ConnectClicked(func() { hp.whitelistImport() })
	ioRow.Append(impBtn)
	expBtn := gtkui.NewButtonWithLabel(hp.a.htr("Exportar", "Export"))
	expBtn.ConnectClicked(func() { hp.whitelistExport() })
	ioRow.Append(expBtn)
	listCard.Append(ioRow)
	box.Append(listCard)
	return box
}

func (hp *hostposPage) whitelistPath() string {
	p := strings.TrimSpace(hp.wl.pathEntry.GetText())
	if p == "" {
		dir := hp.a.dataDir
		if dir == "" {
			dir = filepath.Dir(hp.a.dbPath)
		}
		return filepath.Join(dir, "whitelist.json")
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[2:])
		}
	}
	return p
}

func (hp *hostposPage) whitelistToggled() {
	if hp.wl.applying || !hp.hasSnap {
		return
	}
	want := hp.wl.on.GetActive()
	cur := hp.snap.Config.WhitelistOn
	if want == cur {
		return
	}
	if want {
		// Do not enable until the user confirms the warning.
		hp.wl.applying = true
		hp.wl.on.SetActive(false)
		hp.wl.applying = false
		hp.wl.warnBox.SetVisible(true)
		return
	}
	hp.setWhitelistEnabled(false)
}

func (hp *hostposPage) setWhitelistEnabled(on bool) {
	cfg := hp.cfgCopy()
	hp.run(hp.a.htr("Whitelist actualizada.", "Whitelist updated."), func(ctx context.Context) error {
		return hp.svc.Hotspot.SetWhitelistEnabled(ctx, &cfg, on)
	})
}

func (hp *hostposPage) whitelistAddFromConnected() {
	idx := hp.wl.fromDrop.Selected()
	if idx <= 0 || idx-1 >= len(hp.wl.fromVals) {
		hp.setNotice(hp.a.htr("Selecciona un dispositivo conectado.", "Select a connected device."), "dim")
		return
	}
	mac := hp.wl.fromVals[idx-1]
	var dev *hotspot.Device
	for i := range hp.snap.Devices {
		if hp.snap.Devices[i].MAC == mac {
			dev = &hp.snap.Devices[i]
			break
		}
	}
	if dev == nil {
		return
	}
	entry := hotspot.WhitelistEntry{MAC: dev.MAC, Name: dev.Name, Label: dev.Label}
	hp.run(hp.a.htr("Dispositivo añadido a la Whitelist: %s", "Device added to the Whitelist: %s", dev.MAC),
		func(ctx context.Context) error { return hp.svc.Whitelist.Add(ctx, entry) })
}

func (hp *hostposPage) whitelistImport() {
	path := hp.whitelistPath()
	hp.run(hp.a.htr("Whitelist importada desde %s", "Whitelist imported from %s", path), func(ctx context.Context) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = hp.svc.Whitelist.Import(ctx, data)
		return err
	})
}

func (hp *hostposPage) whitelistExport() {
	path := hp.whitelistPath()
	hp.run(hp.a.htr("Whitelist exportada a %s", "Whitelist exported to %s", path), func(ctx context.Context) error {
		data, err := hp.svc.Whitelist.Export(ctx)
		if err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o600)
	})
}

// applyWhitelist updates the Whitelist switch, connected-device selector and rows.
func (hp *hostposPage) applyWhitelist() {
	if hp.wl.on == nil || !hp.hasSnap {
		return
	}
	cfg := hp.snap.Config
	if hp.wl.on.GetActive() != cfg.WhitelistOn {
		hp.wl.applying = true
		hp.wl.on.SetActive(cfg.WhitelistOn)
		hp.wl.applying = false
	}
	if cfg.WhitelistOn {
		hp.wl.state.SetText(hp.a.htr("Activada: solo dispositivos registrados", "Enabled: registered devices only"))
		hp.wl.warnBox.SetVisible(false)
	} else {
		hp.wl.state.SetText(hp.a.htr("Desactivada: reglas normales de autenticación", "Disabled: normal authentication rules"))
	}

	// Connected device selector.
	var labels []string
	var vals []string
	labels = append(labels, hp.a.htr("— conexiones actuales —", "— current connections —"))
	for _, d := range hp.snap.Devices {
		if !d.Connected {
			continue
		}
		labels = append(labels, fmt.Sprintf("%s (%s)", d.Name, d.MAC))
		vals = append(vals, d.MAC)
	}
	if strings.Join(labels, "\x00") != strings.Join(hp.wl.fromLabels, "\x00") {
		hp.wl.fromDrop.SetItems(labels)
		hp.wl.fromLabels = labels
	}
	hp.wl.fromVals = vals

	entries := make([]hotspot.WhitelistEntry, 0, len(hp.view.whitelist))
	q := strings.ToLower(strings.TrimSpace(hp.wl.query))
	for _, e := range hp.view.whitelist {
		hay := strings.ToLower(e.Name + " " + e.Label + " " + e.MAC)
		if q == "" || strings.Contains(hay, q) {
			entries = append(entries, e)
		}
	}
	var sig strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&sig, "%s|%s|%s|%d;", e.MAC, e.Name, e.Label, e.CreatedAt.Unix())
	}
	s := sig.String()
	if s == hp.wl.sig {
		return
	}
	hp.wl.sig = s
	for _, c := range hp.wl.list.Children() {
		hp.wl.list.Remove(c)
	}
	hp.wl.empty.SetVisible(len(entries) == 0)
	hp.wl.count.SetText(hp.a.htr("%d dispositivos autorizados (de %d en total)", "%d authorised devices (%d total)",
		len(entries), len(hp.view.whitelist)))
	for _, e := range entries {
		entry := e
		row := card()
		row.SetMarginTop(0)
		row.SetMarginBottom(0)
		row.Append(newLabel(fmt.Sprintf("%s · %s", nonEmpty(entry.Name, "—"), entry.MAC), "row-title"))
		row.Append(newWrapLabel(hp.a.htr("Etiqueta: %s · Registrado: %s", "Label: %s · Registered: %s",
			nonEmpty(entry.Label, "—"), entry.CreatedAt.Local().Format("2006-01-02 15:04:05")), "dim"))
		line := gtkui.NewBox(false, 8)
		le := gtkui.NewEntry(entry.Label)
		le.SetPlaceholder(hp.a.htr("Editar etiqueta", "Edit label"))
		le.SetHExpand(true)
		line.Append(le)
		save := gtkui.NewButtonWithLabel(hp.a.htr("Guardar", "Save"))
		save.ConnectClicked(func() {
			mac := entry.MAC
			label := le.GetText()
			hp.run(hp.a.htr("Etiqueta actualizada.", "Label updated."), func(ctx context.Context) error {
				return hp.svc.Whitelist.UpdateLabel(ctx, mac, label)
			})
		})
		line.Append(save)
		row.Append(line)
		del := hp.confirmButton(hp.a.htr("Eliminar", "Remove"), func() {
			mac := entry.MAC
			hp.run(hp.a.htr("Dispositivo eliminado de la Whitelist: %s", "Device removed from Whitelist: %s", mac),
				func(ctx context.Context) error { return hp.svc.Whitelist.Remove(ctx, mac) })
		})
		row.Append(del)
		hp.wl.list.Append(row)
	}
}

// --- Blacklist -------------------------------------------------------------

var blFilterVals = []string{"all", "active", "inactive", "today", "7d", "30d"}

type hpBlacklistUI struct {
	macEntry   *gtkui.Entry
	nameEntry  *gtkui.Entry
	labelEntry *gtkui.Entry
	reason     *gtkui.Entry
	search     *gtkui.Entry
	query      string
	filterDrop *gtkui.DropDown
	count      *gtkui.Label
	list       *gtkui.Box
	empty      *gtkui.Label
	sig        string
}

// buildBlacklistTab constructs the Blacklist section.
func (hp *hostposPage) buildBlacklistTab() *gtkui.Box {
	box := sectionBox()
	box.SetMarginTop(0)
	box.SetMarginStart(0)
	box.SetMarginEnd(0)
	box.SetMarginBottom(0)

	addCard := titledCard(hp.a.htr("Bloquear dispositivo manualmente", "Block a device manually"))
	form := gtkui.NewFlowBox()
	hp.bl.macEntry = gtkui.NewEntry("")
	hp.bl.macEntry.SetPlaceholder(hp.a.htr("MAC (AA:BB:CC:DD:EE:FF)", "MAC (AA:BB:CC:DD:EE:FF)"))
	hp.bl.macEntry.SetSizeRequest(230, -1)
	form.Append(hp.bl.macEntry)
	hp.bl.nameEntry = gtkui.NewEntry("")
	hp.bl.nameEntry.SetPlaceholder(hp.a.htr("Nombre", "Name"))
	form.Append(hp.bl.nameEntry)
	hp.bl.labelEntry = gtkui.NewEntry("")
	hp.bl.labelEntry.SetPlaceholder(hp.a.htr("Etiqueta", "Label"))
	form.Append(hp.bl.labelEntry)
	hp.bl.reason = gtkui.NewEntry("")
	hp.bl.reason.SetPlaceholder(hp.a.htr("Motivo del bloqueo", "Block reason"))
	form.Append(hp.bl.reason)
	addBtn := hp.confirmButton(hp.a.htr("Bloquear permanentemente", "Block permanently"), func() {
		entry := hotspot.BlacklistEntry{
			MAC: hp.bl.macEntry.GetText(), Name: hp.bl.nameEntry.GetText(),
			Label: hp.bl.labelEntry.GetText(), Reason: hp.bl.reason.GetText(),
		}
		hp.bl.macEntry.SetText("")
		hp.bl.nameEntry.SetText("")
		hp.bl.labelEntry.SetText("")
		hp.bl.reason.SetText("")
		cfg := hp.cfgCopy()
		hp.run(hp.a.htr("Dispositivo añadido a la Blacklist.", "Device added to the Blacklist."), func(ctx context.Context) error {
			dev := hotspot.Device{MAC: entry.MAC, Name: entry.Name, Label: entry.Label}
			return hp.svc.Hotspot.BlockDevice(ctx, cfg, dev, entry.Reason)
		})
	})
	form.Append(addBtn)
	addCard.Append(form)
	addCard.Append(newWrapLabel(hp.a.htr(
		"La Blacklist tiene prioridad absoluta sobre la Whitelist. Los bloqueos persisten tras reiniciar.",
		"The Blacklist always overrides the Whitelist. Blocks persist across restarts."), "dim"))
	box.Append(addCard)

	listCard := titledCard(hp.a.htr("Dispositivos bloqueados e historial", "Blocked devices and history"))
	hp.bl.search = gtkui.NewEntry("")
	hp.bl.search.SetPlaceholder(hp.a.htr("Buscar por MAC o nombre…", "Search by MAC or name…"))
	hp.bl.search.ConnectChanged(func() {
		hp.bl.query = hp.bl.search.GetText()
		hp.applyBlacklist()
	})
	hp.bl.filterDrop = gtkui.NewDropDown([]string{
		hp.a.htr("Todos los registros", "All records"),
		hp.a.htr("Solo bloqueos activos", "Active blocks only"),
		hp.a.htr("Solo historial desbloqueado", "Unblocked history only"),
		hp.a.htr("Bloqueados hoy", "Blocked today"),
		hp.a.htr("Últimos 7 días", "Last 7 days"),
		hp.a.htr("Últimos 30 días", "Last 30 days"),
	})
	hp.bl.filterDrop.ConnectSelected(func() { hp.applyBlacklist() })
	listCard.Append(searchToolbar(hp.bl.search, hp.bl.filterDrop))
	hp.bl.count = newWrapLabel("", "dim")
	listCard.Append(hp.bl.count)
	hp.bl.list = gtkui.NewBox(true, 8)
	hp.bl.empty = newWrapLabel(hp.a.htr("No hay registros en la Blacklist.", "No Blacklist records."), "dim")
	listCard.Append(hp.bl.list)
	listCard.Append(hp.bl.empty)
	box.Append(listCard)
	return box
}

// applyBlacklist renders the filtered block list.
func (hp *hostposPage) applyBlacklist() {
	if hp.bl.list == nil || !hp.hasSnap {
		return
	}
	now := time.Now()
	filter := "all"
	if i := hp.bl.filterDrop.Selected(); i >= 0 && i < len(blFilterVals) {
		filter = blFilterVals[i]
	}
	var from, to time.Time
	switch filter {
	case "today":
		from = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	case "7d":
		from = now.Add(-7 * 24 * time.Hour)
	case "30d":
		from = now.Add(-30 * 24 * time.Hour)
	}
	list := hotspot.FilterBlacklist(hp.view.blacklist, hp.bl.query, from, to)
	out := make([]hotspot.BlacklistEntry, 0, len(list))
	for _, e := range list {
		switch filter {
		case "active":
			if e.Active {
				out = append(out, e)
			}
		case "inactive":
			if !e.Active {
				out = append(out, e)
			}
		default:
			out = append(out, e)
		}
	}
	var sig strings.Builder
	for _, e := range out {
		fmt.Fprintf(&sig, "%s|%v|%d|%s;", e.MAC, e.Active, e.BlockedAt.Unix(), e.Reason)
	}
	if sig.String() == hp.bl.sig {
		return
	}
	hp.bl.sig = sig.String()
	for _, c := range hp.bl.list.Children() {
		hp.bl.list.Remove(c)
	}
	hp.bl.empty.SetVisible(len(out) == 0)
	hp.bl.count.SetText(hp.a.htr("%d registros mostrados · %d bloqueos activos", "%d records shown · %d active blocks",
		len(out), countActiveBlocks(hp.view.blacklist)))
	for _, e := range out {
		entry := e
		row := card()
		row.SetMarginTop(0)
		row.SetMarginBottom(0)
		head := gtkui.NewBox(false, 8)
		title := newLabel(fmt.Sprintf("%s · %s", nonEmpty(entry.Name, hp.a.htr("Sin nombre", "Unnamed")), entry.MAC), "row-title")
		title.SetHExpand(true)
		head.Append(title)
		state := hp.a.htr("Desbloqueado", "Unblocked")
		cls := "dim"
		if entry.Active {
			state = hp.a.htr("Bloqueado", "Blocked")
			cls = "bad"
		}
		head.Append(newLabel(state, cls))
		row.Append(head)
		txt := hp.a.htr("Etiqueta: %s · Motivo: %s · Fecha de bloqueo: %s",
			"Label: %s · Reason: %s · Blocked at: %s",
			nonEmpty(entry.Label, "—"), nonEmpty(entry.Reason, "—"),
			entry.BlockedAt.Local().Format("2006-01-02 15:04:05"))
		if !entry.UnblockedAt.IsZero() {
			txt += hp.a.htr(" · Desbloqueado: %s", " · Unblocked: %s",
				entry.UnblockedAt.Local().Format("2006-01-02 15:04:05"))
		}
		row.Append(newWrapLabel(txt, "dim"))
		actions := gtkui.NewFlowBox()
		if entry.Active {
			unblock := gtkui.NewButtonWithLabel(hp.a.htr("Desbloquear", "Unblock"))
			unblock.ConnectClicked(func() {
				mac := entry.MAC
				cfg := hp.cfgCopy()
				hp.run(hp.a.htr("Dispositivo desbloqueado: %s", "Device unblocked: %s", mac), func(ctx context.Context) error {
					return hp.svc.Hotspot.UnblockDevice(ctx, cfg, mac)
				})
			})
			actions.Append(unblock)
		}
		del := hp.confirmButton(hp.a.htr("Eliminar registro", "Delete record"), func() {
			mac := entry.MAC
			active := entry.Active
			cfg := hp.cfgCopy()
			hp.run(hp.a.htr("Registro eliminado de la Blacklist.", "Blacklist record deleted."), func(ctx context.Context) error {
				if active {
					if err := hp.svc.Hotspot.UnblockDevice(ctx, cfg, mac); err != nil {
						return err
					}
				}
				return hp.svc.Blacklist.Delete(ctx, mac)
			})
		})
		actions.Append(del)
		row.Append(actions)
		hp.bl.list.Append(row)
	}
}
