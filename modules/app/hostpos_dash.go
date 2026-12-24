// modules/app/hostpos_dash.go
// HostPOS WiFi Dashboard and Connections tabs: KPI tiles, quick controls and live charts.
// Used by hostpos.go; depends on gtkui, hotspot and the shared section helpers.
package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

type hpKPI struct {
	val *gtkui.Label
	sub *gtkui.Label
}

type hpDashUI struct {
	kpis        map[string]*hpKPI
	rangeDrop   *gtkui.DropDown
	metricDrop  *gtkui.DropDown
	chart       *gtkui.Chart
	connChart   *gtkui.Chart
	consumeBox  *gtkui.Box
	consumeNote *gtkui.Label
	quickState  *gtkui.Label
	quickBand   *gtkui.Label
	quickWl     *gtkui.Label
	toggleBtn   *gtkui.Button
	armedStop   bool
}

type hpConnUI struct {
	summary  *gtkui.Label
	policy   *gtkui.Label
	list     *gtkui.Box
	empty    *gtkui.Label
	maxLabel *gtkui.Label
}

var dashRanges = []string{"60s", "5m", "15m", "1h"}

func (hp *hostposPage) dashRangeKey() string {
	if hp.dash.rangeDrop == nil {
		return "5m"
	}
	idx := hp.dash.rangeDrop.Selected()
	if idx < 0 || idx >= len(dashRanges) {
		return "5m"
	}
	return dashRanges[idx]
}

func (hp *hostposPage) dashMetricKey() string {
	if hp.dash.metricDrop == nil {
		return "total"
	}
	switch hp.dash.metricDrop.Selected() {
	case 0:
		return "download"
	case 1:
		return "upload"
	}
	return "total"
}

// buildDashTab constructs the Dashboard section.
func (hp *hostposPage) buildDashTab() *gtkui.Box {
	box := sectionBox()
	box.SetMarginTop(0)
	box.SetMarginStart(0)
	box.SetMarginEnd(0)
	box.SetMarginBottom(0)

	// KPI tiles.
	box.Append(newLabel(hp.a.htr("Indicadores principales", "Key indicators"), "section-title"))
	flow := gtkui.NewFlowBox()
	titles := [][3]string{
		{"state", "Estado del Hotspot", "Hotspot status"},
		{"connected", "Dispositivos conectados", "Connected devices"},
		{"max", "Máximo de conexiones", "Maximum clients"},
		{"authorized", "Dispositivos autorizados", "Authorised devices"},
		{"blocked", "Dispositivos bloqueados", "Blocked devices"},
		{"down", "Velocidad de descarga", "Download speed"},
		{"up", "Velocidad de subida", "Upload speed"},
		{"total", "Consumo total de datos", "Total data usage"},
		{"uptime", "Tiempo de actividad", "Uptime"},
		{"band", "Banda WiFi utilizada", "WiFi band in use"},
		{"whitelist", "Estado de la Whitelist", "Whitelist status"},
	}
	hp.dash.kpis = map[string]*hpKPI{}
	for _, t := range titles {
		tile, val := metricTile(hp.a.htr(t[1], t[2]), "accent")
		tile.SetSizeRequest(190, -1)
		sub := newWrapLabel("—", "dim")
		tile.Append(sub)
		hp.dash.kpis[t[0]] = &hpKPI{val: val, sub: sub}
		flow.Append(tile)
	}
	box.Append(flow)

	// Quick controls.
	qc := titledCard(hp.a.htr("Controles rápidos", "Quick controls"))
	row := gtkui.NewFlowBox()
	hp.dash.toggleBtn = gtkui.NewButtonWithLabel(hp.a.htr("Activar Hotspot", "Start Hotspot"))
	hp.dash.toggleBtn.ConnectClicked(func() { hp.toggleHotspot() })
	row.Append(hp.dash.toggleBtn)
	restart := hp.confirmButton(hp.a.htr("Reiniciar Hotspot", "Restart Hotspot"), func() {
		cfg := hp.cfgCopy()
		hp.run(hp.a.htr("Hotspot reiniciado.", "Hotspot restarted."), func(ctx context.Context) error {
			return hp.svc.Hotspot.Restart(ctx, cfg)
		})
	})
	row.Append(restart)
	row.Append(hp.confirmButton(hp.a.htr("Desconectar todos", "Disconnect all"), func() {
		cfg := hp.cfgCopy()
		hp.run(hp.a.htr("Todos los dispositivos fueron desconectados.", "All devices were disconnected."), func(ctx context.Context) error {
			return hp.svc.Hotspot.DisconnectAll(ctx, cfg)
		})
	}))
	cfgBtn := gtkui.NewButtonWithLabel(hp.a.htr("Configuración", "Settings"))
	cfgBtn.ConnectClicked(func() { hp.a.showPage("hostpos-config") })
	row.Append(cfgBtn)
	devBtn := gtkui.NewButtonWithLabel(hp.a.htr("Gestionar dispositivos", "Manage devices"))
	devBtn.ConnectClicked(func() { hp.a.showPage("hostpos-devices") })
	row.Append(devBtn)
	qc.Append(row)
	flags := gtkui.NewFlowBox()
	hp.dash.quickState = newLabel("—", "badge")
	hp.dash.quickBand = newLabel("—", "badge")
	hp.dash.quickWl = newLabel("—", "badge")
	flags.Append(hp.dash.quickState)
	flags.Append(hp.dash.quickBand)
	flags.Append(hp.dash.quickWl)
	qc.Append(flags)
	box.Append(qc)

	// Main realtime traffic chart.
	chartCard := titledCard(hp.a.htr("Tráfico de red del Hotspot", "Hotspot network traffic"))
	chartCard.AddCSSClass("chart-card")
	ctrl := gtkui.NewFlowBox()
	ctrl.Append(newLabel(hp.a.htr("Intervalo:", "Interval:"), "dim"))
	hp.dash.rangeDrop = gtkui.NewDropDown([]string{
		hp.a.htr("Últimos 60 segundos", "Last 60 seconds"),
		hp.a.htr("Últimos 5 minutos", "Last 5 minutes"),
		hp.a.htr("Últimos 15 minutos", "Last 15 minutes"),
		hp.a.htr("Última hora", "Last hour"),
	})
	hp.dash.rangeDrop.SetSelected(1)
	hp.dash.rangeDrop.ConnectSelected(func() { hp.reloadSoon() })
	ctrl.Append(hp.dash.rangeDrop)
	ctrl.Append(newLabel(hp.a.htr("Descarga", "Download"), "rx"))
	ctrl.Append(newLabel(hp.a.htr("Subida", "Upload"), "tx"))
	chartCard.Append(ctrl)
	hp.dash.chart = hp.a.newChart("hostpos-traffic", 230)
	hp.dash.chart.SetValueFormat(hp.formatRate, hp.a.htr("Descarga", "Download"), hp.a.htr("Subida", "Upload"))
	chartCard.Append(hp.dash.chart)
	box.Append(chartCard)

	// Connections evolution chart.
	connCard := titledCard(hp.a.htr("Dispositivos conectados en el tiempo", "Connected devices over time"))
	hp.dash.connChart = hp.a.newChart("hostpos-connected", 150)
	hp.dash.connChart.SetValueFormat(func(v float64) string {
		return fmt.Sprintf("%.0f", v)
	}, hp.a.htr("Conectados", "Connected"), "")
	connCard.Append(hp.dash.connChart)
	box.Append(connCard)

	// Consumption per device.
	consCard := titledCard(hp.a.htr("Consumo por dispositivo", "Consumption by device"))
	consCard.Append(newWrapLabel(hp.a.htr(
		"Los dispositivos con mayor consumo de datos en el intervalo seleccionado.",
		"Devices with the highest data usage in the selected interval."), "dim"))
	hp.dash.metricDrop = gtkui.NewDropDown([]string{
		hp.a.htr("Descarga", "Download"),
		hp.a.htr("Subida", "Upload"),
		hp.a.htr("Consumo total", "Total usage"),
	})
	hp.dash.metricDrop.SetSelected(2)
	hp.dash.metricDrop.ConnectSelected(func() { hp.reloadSoon() })
	consCard.Append(hp.dash.metricDrop)
	hp.dash.consumeBox = gtkui.NewBox(true, 6)
	hp.dash.consumeNote = newWrapLabel("", "dim")
	consCard.Append(hp.dash.consumeBox)
	consCard.Append(hp.dash.consumeNote)
	box.Append(consCard)
	return box
}

// toggleHotspot starts or stops the hotspot, confirming a stop when clients could be affected.
func (hp *hostposPage) toggleHotspot() {
	cfg := hp.cfgCopy()
	if hp.snap.Status.Running {
		if !hp.dash.armedStop {
			hp.dash.armedStop = true
			hp.setNotice(hp.a.htr(
				"Pulsa de nuevo para desactivar el Hotspot; los clientes se desconectarán.",
				"Click again to stop the Hotspot; clients will be disconnected."), "dim")
			hp.applyDashboard()
			return
		}
		hp.dash.armedStop = false
		hp.run(hp.a.htr("Hotspot desactivado.", "Hotspot stopped."), func(ctx context.Context) error {
			return hp.svc.Hotspot.Stop(ctx, cfg)
		})
		return
	}
	hp.run(hp.a.htr("Hotspot activado.", "Hotspot started."), func(ctx context.Context) error {
		return hp.svc.Hotspot.Start(ctx, cfg)
	})
}

// applyDashboard updates the Dashboard widgets from the current snapshot and view.
func (hp *hostposPage) applyDashboard() {
	if hp.active != "hostpos-dashboard" {
		return
	}
	s := hp.snap
	cfg := s.Config
	running := s.Status.Running
	set := func(key, val, sub string) {
		if k, ok := hp.dash.kpis[key]; ok {
			k.val.SetText(val)
			k.sub.SetText(sub)
		}
	}
	connected, authorized, blocked := 0, len(hp.view.whitelist), 0
	var down, up, total float64
	for _, d := range s.Devices {
		if d.Connected {
			connected++
		}
		down += d.DownloadBPS
		up += d.UploadBPS
		total += float64(d.TotalBytes)
	}
	for _, b := range hp.view.blacklist {
		if b.Active {
			blocked++
		}
	}
	stateTxt, stateSub := hp.a.htr("Desactivado", "Stopped"), ""
	if running {
		stateTxt = hp.a.htr("Activo", "Active")
		stateSub = hp.a.htr("SSID: %s", "SSID: %s", nonEmpty(s.Status.SSID, cfg.SSID))
	} else if s.LastError != "" {
		stateSub = trimPreview(s.LastError, 70)
	} else if s.Status.LastError != "" {
		stateSub = trimPreview(s.Status.LastError, 70)
	}
	set("state", stateTxt, stateSub)
	set("connected", fmt.Sprintf("%d", connected), hp.a.htr("de %d permitidos", "of %d allowed", cfg.MaxClients))
	set("max", fmt.Sprintf("%d", cfg.MaxClients), hp.a.htr("Conexiones simultáneas", "Simultaneous connections"))
	set("authorized", fmt.Sprintf("%d", authorized), hp.a.htr("Registrados en Whitelist", "Listed in Whitelist"))
	set("blocked", fmt.Sprintf("%d", blocked), hp.a.htr("Bloqueos activos", "Active blocks"))
	set("down", hp.formatRate(down), hp.a.htr("Agregado de clientes", "Client aggregate"))
	set("up", hp.formatRate(up), hp.a.htr("Agregado de clientes", "Client aggregate"))
	set("total", hp.formatBytes(uint64(total)), hp.a.htr("Consumo acumulado persistido", "Persisted cumulative usage"))
	set("uptime", hp.formatDuration(s.Status.UptimeSeconds), hp.a.htr("Desde el último inicio", "Since last start"))
	bandTxt := hp.bandLabel(cfg.Band)
	if running && s.Status.Band != "" {
		bandTxt = hp.bandLabel(s.Status.Band)
	}
	bandSub := ""
	if running && s.Status.Channel > 0 {
		bandSub = hp.a.htr("Canal %d", "Channel %d", s.Status.Channel)
	}
	set("band", bandTxt, bandSub)
	wlTxt, wlSub := hp.a.htr("Desactivada", "Off"), hp.a.htr("Reglas normales de autenticación", "Normal authentication rules")
	if cfg.WhitelistOn {
		wlTxt = hp.a.htr("Activada", "On")
		wlSub = hp.a.htr("Solo dispositivos registrados", "Registered devices only")
	}
	set("whitelist", wlTxt, wlSub)

	if hp.dash.toggleBtn != nil {
		if running {
			hp.dash.toggleBtn.SetLabel(hp.a.htr("Desactivar Hotspot", "Stop Hotspot"))
		} else {
			hp.dash.toggleBtn.SetLabel(hp.a.htr("Activar Hotspot", "Start Hotspot"))
		}
	}
	setLabelText(hp.dash.quickState, hp.a.htr("Hotspot: %s", "Hotspot: %s", stateTxt))
	setLabelText(hp.dash.quickBand, hp.a.htr("Banda: %s", "Band: %s", bandTxt))
	setLabelText(hp.dash.quickWl, hp.a.htr("Whitelist: %s", "Whitelist: %s", wlTxt))

	// Main traffic chart.
	tr := hp.view.traffic
	labels := make([]string, len(tr.Timestamps))
	for i, t := range tr.Timestamps {
		labels[i] = t.Local().Format("15:04:05")
	}
	peak := 0.0
	for i := range tr.Download {
		if tr.Download[i] > peak {
			peak = tr.Download[i]
		}
		if i < len(tr.Upload) && tr.Upload[i] > peak {
			peak = tr.Upload[i]
		}
	}
	hp.dash.chart.SetLabels(labels)
	hp.dash.chart.SetSeries(tr.Download, tr.Upload, chartAxisMax(peak))
	hp.dash.connChart.SetLabels(labels)
	conn := make([]float64, len(tr.Connected))
	maxC := 0.0
	for i, c := range tr.Connected {
		conn[i] = float64(c)
		if float64(c) > maxC {
			maxC = float64(c)
		}
	}
	hp.dash.connChart.SetSeries(conn, nil, chartAxisMax(maxC))

	// Consumption bars.
	hp.renderConsumption(hp.dash.consumeBox, hp.dash.metricDrop.Selected())
	if hp.view.err != "" {
		hp.dash.consumeNote.SetText(hp.a.htr("Aviso de datos: %v", "Data warning: %v", hp.view.err))
	} else if len(hp.view.consumption) == 0 {
		hp.dash.consumeNote.SetText(hp.a.htr(
			"Todavía no hay consumo por dispositivo en este intervalo.",
			"No per-device consumption recorded in this interval yet."))
	} else {
		hp.dash.consumeNote.SetText("")
	}
}

// renderConsumption draws horizontal consumption bars for the top devices.
func (hp *hostposPage) renderConsumption(box *gtkui.Box, metricIdx int) {
	if box == nil {
		return
	}
	for _, m := range box.Children() {
		box.Remove(m)
	}
	items := hp.view.consumption
	if len(items) == 0 {
		return
	}
	var maxVal float64
	vals := make([]float64, len(items))
	for i, c := range items {
		var v uint64
		switch metricIdx {
		case 0:
			v = c.Download
		case 1:
			v = c.Upload
		default:
			v = c.Total
		}
		vals[i] = float64(v)
		if vals[i] > maxVal {
			maxVal = vals[i]
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}
	limit := len(items)
	if limit > 8 {
		limit = 8
	}
	for i := 0; i < limit; i++ {
		c := items[i]
		row := gtkui.NewBox(false, 10)
		name := c.Name
		if c.Label != "" {
			name = c.Label + " · " + c.Name
		}
		if name == "" {
			name = c.MAC
		}
		title := newLabel(fmt.Sprintf("%s (%s)", trimPreview(name, 28), c.MAC), "")
		title.SetSizeRequest(230, -1)
		row.Append(title)
		bar := gtkui.NewProgressBar()
		bar.SetShowText(false)
		bar.SetHExpand(true)
		bar.SetFraction(vals[i] / maxVal)
		row.Append(bar)
		val := newLabel(hp.formatBytes(uint64(vals[i])), "accent")
		val.SetSizeRequest(90, -1)
		val.SetXAlign(1)
		row.Append(val)
		box.Append(row)
	}
}

// bandLabel returns the localized name of a band constant.
func (hp *hostposPage) bandLabel(band string) string {
	switch band {
	case hotspot.Band24:
		return "2.4 GHz"
	case hotspot.Band5:
		return "5 GHz"
	case hotspot.BandDual:
		return hp.a.htr("Dual Band (2.4 + 5 GHz)", "Dual Band (2.4 + 5 GHz)")
	case hotspot.BandAuto:
		return hp.a.htr("Automático", "Automatic")
	case "":
		return "—"
	}
	return band
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// buildConnectionsTab constructs the Connections section.
func (hp *hostposPage) buildConnectionsTab() *gtkui.Box {
	box := sectionBox()
	box.SetMarginTop(0)
	box.SetMarginStart(0)
	box.SetMarginEnd(0)
	box.SetMarginBottom(0)
	summary := titledCard(hp.a.htr("Conexiones activas", "Active connections"))
	hp.conn.summary = newWrapLabel("—", "dim")
	hp.conn.maxLabel = newWrapLabel("—", "accent")
	summary.Append(hp.conn.summary)
	summary.Append(hp.conn.maxLabel)
	box.Append(summary)
	pol := titledCard(hp.a.htr("Política de conexión", "Connection policy"))
	hp.conn.policy = newWrapLabel("—", "dim")
	pol.Append(hp.conn.policy)
	box.Append(pol)
	listCard := titledCard(hp.a.htr("Clientes conectados ahora", "Currently connected clients"))
	hp.conn.empty = newWrapLabel(hp.a.htr("No hay dispositivos conectados.", "No devices are connected."), "dim")
	hp.conn.list = gtkui.NewBox(true, 6)
	listCard.Append(hp.conn.list)
	listCard.Append(hp.conn.empty)
	box.Append(listCard)
	return box
}

// applyConnections updates the Connections tab.
func (hp *hostposPage) applyConnections() {
	if hp.conn.summary == nil {
		return
	}
	s := hp.snap
	cfg := s.Config
	connected := make([]hotspot.Device, 0)
	for _, d := range s.Devices {
		if d.Connected {
			connected = append(connected, d)
		}
	}
	state := hp.a.htr("Hotspot desactivado", "Hotspot stopped")
	if s.Status.Running {
		state = hp.a.htr("Hotspot activo", "Hotspot active")
	}
	hp.conn.summary.SetText(hp.a.htr("%s · %d de %d conexiones simultáneas permitidas.",
		"%s · %d of %d simultaneous connections allowed.", state, len(connected), cfg.MaxClients))
	hp.conn.maxLabel.SetText(hp.a.htr("Máximo configurado: %d clientes · Tiempo máximo: %s · Inactividad: %s",
		"Configured maximum: %d clients · Max session: %s · Idle timeout: %s",
		cfg.MaxClients, hp.minutesLabel(cfg.MaxConnectionMinutes), hp.minutesLabel(cfg.IdleTimeoutMinutes)))
	iso := hp.a.htr("desactivado", "off")
	if cfg.ClientIsolation {
		iso = hp.a.htr("activado", "on")
	}
	net := hp.a.htr("Internet permitido", "Internet allowed")
	if cfg.LocalOnly {
		net = hp.a.htr("solo red local", "local network only")
	} else if !cfg.AllowInternet {
		net = hp.a.htr("Internet bloqueado", "Internet blocked")
	}
	auto := hp.a.htr("no", "no")
	if cfg.AutoDisconnectUnauth {
		auto = hp.a.htr("sí", "yes")
	}
	hp.conn.policy.SetText(hp.a.htr(
		"Aislamiento entre clientes: %s · Acceso: %s · Desconexión automática de no autorizados: %s",
		"Client isolation: %s · Access: %s · Auto-disconnect unauthorised: %s", iso, net, auto))

	for _, m := range hp.conn.list.Children() {
		hp.conn.list.Remove(m)
	}
	hp.conn.empty.SetVisible(len(connected) == 0)
	for _, d := range connected {
		row := card()
		row.SetMarginTop(0)
		row.SetMarginBottom(0)
		head := gtkui.NewBox(false, 8)
		title := newLabel(d.Name, "row-title")
		title.SetHExpand(true)
		head.Append(title)
		row.Append(head)
		sig := hp.a.htr("Sin señal", "No signal")
		if d.HasSignal {
			sig = fmt.Sprintf("%d dBm (%d%%)", d.SignalDBM, d.SignalQuality)
		}
		sub := fmt.Sprintf("%s · IP %s · MAC %s · %s · %s",
			hp.formatDuration(int64(d.InactiveMS)/1000), nonEmpty(d.IP, "—"), d.MAC, sig,
			hp.a.htr("descarga %s / subida %s", "down %s / up %s",
				hp.formatRate(d.DownloadBPS), hp.formatRate(d.UploadBPS)))
		row.Append(newWrapLabel(sub, "dim"))
		device := d
		kick := hp.confirmButton(hp.a.htr("Expulsar", "Kick"), func() {
			cfg := hp.cfgCopy()
			dev := device
			hp.run(hp.a.htr("Dispositivo expulsado: %s", "Device kicked: %s", dev.MAC), func(ctx context.Context) error {
				return hp.svc.Hotspot.KickDevice(ctx, cfg, dev)
			})
		})
		row.Append(kick)
		hp.conn.list.Append(row)
	}
}

func (hp *hostposPage) minutesLabel(m int) string {
	if m <= 0 {
		return hp.a.htr("sin límite", "unlimited")
	}
	return fmt.Sprintf("%d min", m)
}
