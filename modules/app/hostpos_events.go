// modules/app/hostpos_events.go
// HostPOS WiFi event log tab: filters, detail inspection and CSV/JSON export.
// Used by hostpos.go; depends on hotspot, gtkui and the HostPOS UI helpers.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

// hpEventsUI holds the widgets of the event log tab.
type hpEventsUI struct {
	typeDrop  *gtkui.DropDown
	typeVals  []string
	rangeDrop *gtkui.DropDown
	rangeVals []string
	search    *gtkui.Entry
	count     *gtkui.Label
	list      *gtkui.Box
	empty     *gtkui.Label
	sig       string
	last      []hotspot.Event
}

func (hp *hostposPage) eventTypeLabel(t string) string {
	switch t {
	case hotspot.EvHotspotStarted:
		return hp.a.htr("Hotspot activado", "Hotspot started")
	case hotspot.EvHotspotStopped:
		return hp.a.htr("Hotspot desactivado", "Hotspot stopped")
	case hotspot.EvHotspotRestarted:
		return hp.a.htr("Hotspot reiniciado", "Hotspot restarted")
	case hotspot.EvHotspotError:
		return hp.a.htr("Error del Hotspot", "Hotspot error")
	case hotspot.EvDeviceConnected:
		return hp.a.htr("Dispositivo conectado", "Device connected")
	case hotspot.EvDeviceDisconnected:
		return hp.a.htr("Dispositivo desconectado", "Device disconnected")
	case hotspot.EvDeviceKicked:
		return hp.a.htr("Dispositivo expulsado", "Device kicked")
	case hotspot.EvDeviceBlocked:
		return hp.a.htr("Dispositivo bloqueado", "Device blocked")
	case hotspot.EvDeviceUnblocked:
		return hp.a.htr("Dispositivo desbloqueado", "Device unblocked")
	case hotspot.EvWhitelistChanged:
		return hp.a.htr("Cambio en Whitelist", "Whitelist changed")
	case hotspot.EvBlacklistChanged:
		return hp.a.htr("Cambio en Blacklist", "Blacklist changed")
	case hotspot.EvPasswordChanged:
		return hp.a.htr("Cambio de contraseña", "Password changed")
	case hotspot.EvSecurityChanged:
		return hp.a.htr("Cambio de seguridad", "Security changed")
	case hotspot.EvConfigChanged:
		return hp.a.htr("Cambio de configuración", "Configuration changed")
	case hotspot.EvConfigRollback:
		return hp.a.htr("Configuración restaurada", "Configuration rolled back")
	case hotspot.EvConnectionRejected:
		return hp.a.htr("Conexión rechazada", "Connection rejected")
	case hotspot.EvLabelChanged:
		return hp.a.htr("Etiqueta modificada", "Label changed")
	case hotspot.EvBandwidthChanged:
		return hp.a.htr("Límites de velocidad", "Bandwidth limits changed")
	case hotspot.EvDHCPChanged:
		return hp.a.htr("Cambio DHCP", "DHCP changed")
	case hotspot.EvSettingsChanged:
		return hp.a.htr("Ajustes modificados", "Settings changed")
	case hotspot.EvSystemError:
		return hp.a.htr("Error del sistema", "System error")
	}
	return t
}

// buildEventsTab creates the filter toolbar, export buttons and event list.
func (hp *hostposPage) buildEventsTab() *gtkui.Box {
	page := sectionBox()
	e := &hp.ev
	bar := titledCard(hp.a.htr("Filtros del registro de eventos", "Event log filters"))
	row := gtkui.NewBox(false, 8)
	e.typeVals = append([]string{}, hotspot.EventTypes...)
	typeLabels := []string{hp.a.htr("Todos los tipos", "All types")}
	for _, t := range e.typeVals {
		typeLabels = append(typeLabels, hp.eventTypeLabel(t))
	}
	e.typeDrop = gtkui.NewDropDown(typeLabels)
	e.typeDrop.ConnectSelected(func() { hp.reloadSoon() })
	e.rangeVals = []string{"1h", "24h", "7d", "30d", "all"}
	e.rangeDrop = gtkui.NewDropDown([]string{hp.a.htr("Última hora", "Last hour"), hp.a.htr("Últimas 24 horas", "Last 24 hours"),
		hp.a.htr("Últimos 7 días", "Last 7 days"), hp.a.htr("Últimos 30 días", "Last 30 days"), hp.a.htr("Todo el historial", "All history")})
	e.rangeDrop.SetSelected(3)
	e.rangeDrop.ConnectSelected(func() { hp.reloadSoon() })
	e.search = gtkui.NewEntry("")
	e.search.SetPlaceholder(hp.a.htr("Buscar por dispositivo, MAC, mensaje o detalle…", "Search by device, MAC, message or detail…"))
	e.search.ConnectChanged(func() { hp.reloadSoon() })
	row.Append(e.typeDrop)
	row.Append(e.rangeDrop)
	bar.Append(row)
	bar.Append(e.search)
	exp := gtkui.NewBox(false, 8)
	csvBtn := gtkui.NewButtonWithLabel(hp.a.htr("Exportar CSV", "Export CSV"))
	csvBtn.ConnectClicked(func() { hp.exportEvents("csv") })
	jsonBtn := gtkui.NewButtonWithLabel(hp.a.htr("Exportar JSON", "Export JSON"))
	jsonBtn.ConnectClicked(func() { hp.exportEvents("json") })
	exp.Append(csvBtn)
	exp.Append(jsonBtn)
	bar.Append(exp)
	e.count = newWrapLabel("", "dim")
	bar.Append(e.count)
	page.Append(bar)
	listCard := titledCard(hp.a.htr("Actividad registrada", "Recorded activity"))
	e.empty = newWrapLabel("", "dim")
	listCard.Append(e.empty)
	e.list = gtkui.NewBox(true, 8)
	listCard.Append(e.list)
	page.Append(listCard)
	return page
}

// applyEvents rebuilds the event list when the filtered data changed.
func (hp *hostposPage) applyEvents() {
	e := &hp.ev
	if e.list == nil {
		return
	}
	if hp.active != "hostpos-registry" {
		return
	}
	e.last = hp.view.events
	events := hp.view.events
	e.count.SetText(hp.a.htr("Mostrando %d eventos (máximo 300, ordenados del más reciente al más antiguo).",
		"Showing %d events (up to 300, newest first).", len(events)))
	e.empty.SetText(hp.a.htr("No hay eventos que coincidan con los filtros seleccionados.", "No events match the selected filters."))
	if len(events) == 0 {
		for _, child := range e.list.Children() {
			e.list.Remove(child)
		}
		e.empty.SetVisible(true)
		e.sig = ""
		return
	}
	e.empty.SetVisible(false)
	var sig strings.Builder
	for i := range events {
		sig.WriteString(strconv.FormatInt(events[i].ID, 10))
		sig.WriteByte(',')
	}
	sig.WriteString(e.search.GetText())
	if sig.String() == e.sig {
		// Keep list; count already updated.
		return
	}
	e.sig = sig.String()
	for _, child := range e.list.Children() {
		e.list.Remove(child)
	}
	for _, ev := range events {
		row := gtkui.NewBox(true, 3)
		row.AddCSSClass("card")
		head := gtkui.NewBox(false, 8)
		head.Append(newLabel(ev.TS.Local().Format("2006-01-02 15:04:05"), "dim"))
		sevClass := "accent"
		switch ev.Severity {
		case "warning":
			sevClass = "bad"
		case "error":
			sevClass = "bad"
		case "info":
			sevClass = "dim"
		}
		head.Append(newLabel(hp.eventTypeLabel(ev.Type), "row-title"))
		head.Append(newLabel(ev.Severity, sevClass))
		row.Append(head)
		if ev.DeviceMAC != "" || ev.DeviceName != "" {
			row.Append(newLabel(strings.TrimSpace(ev.DeviceName+" · "+ev.DeviceMAC), "dim"))
		}
		if ev.Message != "" {
			row.Append(newWrapLabel(ev.Message, ""))
		}
		if ev.Details != "" {
			row.Append(newWrapLabel(hp.a.htr("Detalles: ", "Details: ")+ev.Details, "dim"))
		}
		e.list.Append(row)
	}
}

// exportEvents writes the currently displayed events as CSV or JSON in the data directory.
func (hp *hostposPage) exportEvents(format string) {
	events := hp.ev.last
	stamp := time.Now().Format("20060102-150405")
	dir := hp.a.dataDir
	if dir == "" {
		dir = filepath.Dir(hp.a.dbPath)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		hp.setNotice(hp.a.htr("No se pudo crear el directorio de exportación: %v", "Could not create export directory: %v", err), "bad")
		return
	}
	var data []byte
	var err error
	var path string
	if format == "json" {
		path = filepath.Join(dir, "hostpos-events-"+stamp+".json")
		if events == nil {
			events = []hotspot.Event{}
		}
		data, err = json.MarshalIndent(events, "", "  ")
	} else {
		path = filepath.Join(dir, "hostpos-events-"+stamp+".csv")
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"id", "timestamp", "type", "severity", "device_mac", "device_name", "message", "details"})
		for _, ev := range events {
			_ = w.Write([]string{
				strconv.FormatInt(ev.ID, 10), ev.TS.Local().Format(time.RFC3339), ev.Type, ev.Severity,
				ev.DeviceMAC, ev.DeviceName, ev.Message, ev.Details,
			})
		}
		w.Flush()
		err = w.Error()
		data = buf.Bytes()
	}
	if err == nil {
		err = os.WriteFile(path, data, 0o600)
	}
	if err != nil {
		hp.setNotice(hp.a.htr("No se pudo exportar el registro: %v", "Could not export the log: %v", err), "bad")
		return
	}
	hp.setNotice(hp.a.htr("Registro exportado a %s", "Log exported to %s", path), "ok")
	_ = fmt.Sprintf
}
