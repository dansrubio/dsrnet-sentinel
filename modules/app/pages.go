// modules/app/pages.go
// Extra tab pages: Diagnostics, Wi-Fi, Statistics and Configuration & About.
// Used by window.go; depends on modules/dashboard, modules/platform and the minimal GTK binding (gtkui).
package main

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// framedBox builds a titled card (GtkFrame) with a padded vertical box inside.
func framedBox(title string) (*gtkui.Frame, *gtkui.Box) {
	frame := gtkui.NewFrame(title)
	box := gtkui.NewBox(true, 8)
	box.SetMarginTop(12)
	box.SetMarginBottom(12)
	box.SetMarginStart(12)
	box.SetMarginEnd(12)
	frame.SetChild(box)
	return frame, box
}

// infoLine appends a "Label: value" row to box.
func infoLine(box *gtkui.Box, label, value string) {
	row := gtkui.NewBox(false, 8)
	row.Append(newLabel(label+":", "dim"))
	row.Append(newLabel(value, ""))
	box.Append(row)
}

// appVersion returns the link-time version or, for development builds, the
// short VCS revision when available.
func appVersion() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 8 {
			return "dev (" + s.Value[:8] + ")"
		}
	}
	return version
}

// --- Diagnostics (Fase 4: pendiente, sin datos simulados) -------------------

func (a *app) buildDiagnostics() *gtkui.Box {
	box := pageBox()
	box.Append(newLabel("Herramientas de diagnóstico", "section-title"))
	intro := newLabel("Cada herramienta se implementará en la Fase 4 con datos reales. Hasta entonces se muestran como pendientes: ningún resultado es inventado.", "dim")
	intro.SetWrap(true)
	box.Append(intro)

	tools := []struct{ title, desc string }{
		{"Ping", "Latencia, pérdida de paquetes, estadísticas e historial por objetivo. Los datos del demonio ya se ven en la pestaña Network."},
		{"Traceroute / Tracepath", "Saltos de red: IP de cada salto, latencia y tiempo de respuesta."},
		{"DNS Lookup", "Registros A, AAAA, MX, TXT, NS y CNAME, con tiempo de resolución."},
		{"Whois", "Información de dominios e IP: registrador y ASN cuando esté disponible."},
		{"Port Scanner", "Escaneo de puertos TCP/UDP con detección de servicios. Solo sobre sistemas propios o autorizados."},
		{"IP Lookup", "Información de una IP: ASN, organización y ubicación aproximada."},
		{"Speed Test", "Velocidad de descarga, de subida, latencia y jitter."},
		{"SSL / TLS Checker", "Certificados, caducidad, emisor, versión TLS e información de seguridad."},
		{"HTTP Headers", "Cabeceras HTTP, código de respuesta, servidor y redirecciones."},
	}
	for _, tool := range tools {
		frame, inner := framedBox(tool.title)
		desc := newLabel(tool.desc, "dim")
		desc.SetWrap(true)
		inner.Append(desc)
		inner.Append(newLabel("Estado: pendiente · Fase 4", "dim"))
		box.Append(frame)
	}
	return box
}

// --- Wi-Fi -------------------------------------------------------------------

func (a *app) buildWifi() *gtkui.Box {
	box := pageBox()
	box.Append(newLabel("Wi-Fi", "section-title"))

	frame, inner := framedBox("Interfaces inalámbricas")
	a.wifiList = newLabel("", "")
	a.wifiList.SetWrap(true)
	a.wifiEmpty = newLabel("No se han detectado interfaces inalámbricas (wl*). Si usas Wi-Fi, aparecerán aquí con su velocidad actual.", "dim")
	a.wifiEmpty.SetWrap(true)
	inner.Append(a.wifiList)
	inner.Append(a.wifiEmpty)
	box.Append(frame)

	frame2, inner2 := framedBox("Análisis Wi-Fi (próximamente)")
	desc := newLabel("SSID, BSSID, canal, frecuencia, señal RSSI, seguridad y redes detectadas llegarán en la Fase 5. La disponibilidad depende del hardware y de los permisos del sistema.", "dim")
	desc.SetWrap(true)
	inner2.Append(desc)
	inner2.Append(newLabel("Estado: pendiente · Fase 5", "dim"))
	box.Append(frame2)
	return box
}

func (a *app) updateWifi(snap dashboard.Snapshot) {
	var lines []string
	for _, f := range snap.Interfaces {
		if strings.HasPrefix(f.Iface, "wl") {
			lines = append(lines, fmt.Sprintf("%s · ↓ %s · ↑ %s", f.Iface,
				dashboard.FormatRate(f.RxRate), dashboard.FormatRate(f.TxRate)))
		}
	}
	a.wifiList.SetText(strings.Join(lines, "\n"))
	a.wifiList.SetVisible(len(lines) > 0)
	a.wifiEmpty.SetVisible(len(lines) == 0)
}

// --- Statistics --------------------------------------------------------------

func (a *app) buildStats() *gtkui.Box {
	box := pageBox()
	box.Append(newLabel("Estadísticas", "section-title"))

	frame, inner := framedBox("Consumo de datos")
	a.stUsage = newLabel("", "")
	a.stUsage.SetWrap(true)
	inner.Append(a.stUsage)
	box.Append(frame)

	frame, inner = framedBox("Eventos")
	a.stEvents = newLabel("", "")
	inner.Append(a.stEvents)
	box.Append(frame)

	frame, inner = framedBox("Latencia (ping)")
	a.stPing = newLabel("", "")
	a.stPing.SetWrap(true)
	inner.Append(a.stPing)
	box.Append(frame)

	frame, inner = framedBox("Exportación (próximamente)")
	desc := newLabel("Exportar estadísticas e históricos a CSV/JSON llegará en la Fase 6.", "dim")
	desc.SetWrap(true)
	inner.Append(desc)
	inner.Append(newLabel("Estado: pendiente · Fase 6", "dim"))
	box.Append(frame)
	return box
}

func (a *app) updateStats(snap dashboard.Snapshot) {
	u := snap.Usage
	a.stUsage.SetText(fmt.Sprintf("Hoy: ↓ %s · ↑ %s\nEste mes: ↓ %s · ↑ %s\nProyección a fin de mes: ↓ %s · ↑ %s",
		dashboard.FormatBytes(u.DayRxBytes), dashboard.FormatBytes(u.DayTxBytes),
		dashboard.FormatBytes(u.MonthRxBytes), dashboard.FormatBytes(u.MonthTxBytes),
		dashboard.FormatBytes(u.ProjRxBytes), dashboard.FormatBytes(u.ProjTxBytes)))
	a.stEvents.SetText(fmt.Sprintf("Abiertos: %d · En las últimas 24 horas: %d", snap.EventsOpen, snap.Events24h))

	var okCount int
	var sum, minRTT, maxRTT float64
	for _, p := range snap.Ping {
		if !p.OK {
			continue
		}
		if okCount == 0 || p.RTTMS < minRTT {
			minRTT = p.RTTMS
		}
		if okCount == 0 || p.RTTMS > maxRTT {
			maxRTT = p.RTTMS
		}
		sum += p.RTTMS
		okCount++
	}
	if okCount == 0 {
		a.stPing.SetText("Todavía no hay mediciones de latencia.")
		return
	}
	a.stPing.SetText(fmt.Sprintf("Mejor: %s ms · Promedio: %s ms · Peor: %s ms (sobre %d objetivos)",
		decimalES(minRTT), decimalES(sum/float64(okCount)), decimalES(maxRTT), okCount))
}

// --- Configuration & About ---------------------------------------------------

func (a *app) buildConfig() *gtkui.Box {
	box := pageBox()
	box.Append(newLabel("Configuration & About", "section-title"))

	// About the project (first, per specification).
	frame, inner := framedBox("About the project")
	inner.Append(newLabel("Network Inspector", "title-big"))
	desc := newLabel("Network Inspector es una herramienta de código abierto orientada a la inspección, monitorización, diagnóstico y análisis de redes. Reúne diferentes utilidades de administración y análisis de tráfico en una interfaz modular, moderna y fácil de utilizar.", "")
	desc.SetWrap(true)
	inner.Append(desc)
	infoLine(inner, "Nombre del proyecto", "Network Inspector (motor dsrnet-sentinel)")
	infoLine(inner, "Versión actual", appVersion())
	infoLine(inner, "Estado de desarrollo", "Fase 1 en curso — ver DEVELOPMENT_PROGRESS.md")
	infoLine(inner, "Plataforma principal", "Linux")
	infoLine(inner, "Tecnologías utilizadas", "Go, GTK 4, SQLite")
	infoLine(inner, "Autor / desarrollador", "dansrubio")
	inner.Append(gtkui.NewLinkButtonWithURI("https://github.com/dansrubio", "Repositorio en GitHub: github.com/dansrubio"))
	box.Append(frame)

	// Developer.
	frame, inner = framedBox("Developer")
	inner.Append(gtkui.NewLinkButtonWithURI("https://t.me/dansrubio", "Telegram: @dansrubio"))
	inner.Append(gtkui.NewLinkButtonWithURI("https://github.com/dansrubio", "GitHub: github.com/dansrubio"))
	box.Append(frame)

	// Application information.
	frame, inner = framedBox("Application information")
	infoLine(inner, "Versión de la aplicación", appVersion())
	infoLine(inner, "Versión de Python", "no aplica (aplicación en Go)")
	infoLine(inner, "Sistema operativo", runtime.GOOS)
	infoLine(inner, "Kernel", platform.KernelRelease())
	infoLine(inner, "Arquitectura", runtime.GOARCH)
	infoLine(inner, "Dependencias principales", "Go (stdlib), GTK 4, SQLite (modernc)")
	box.Append(frame)

	// Configuration.
	frame, inner = framedBox("Configuration")
	a.cfgAuto = gtkui.NewCheckButtonWithLabel("Actualización automática de datos")
	a.cfgAuto.SetActive(true)
	a.cfgAuto.ConnectToggled(func() {
		a.paused = !a.cfgAuto.GetActive()
		if !a.paused {
			a.tickCount = 0
			a.refresh()
		}
	})
	inner.Append(a.cfgAuto)

	a.cfgIntervalLabel = newLabel(fmt.Sprintf("Intervalo de actualización: cada %d s", a.refreshSecs), "")
	inner.Append(a.cfgIntervalLabel)
	row := gtkui.NewBox(false, 8)
	for _, secs := range []int{1, 2, 5} {
		btn := gtkui.NewButtonWithLabel(fmt.Sprintf("%d s", secs))
		btn.ConnectClicked(func() {
			a.refreshSecs = secs
			a.tickCount = 0
			a.cfgIntervalLabel.SetText(fmt.Sprintf("Intervalo de actualización: cada %d s", secs))
		})
		row.Append(btn)
	}
	inner.Append(row)

	a.cfgThemeLabel = newLabel("Tema actual: Automático", "")
	inner.Append(a.cfgThemeLabel)
	row = gtkui.NewBox(false, 8)
	for _, theme := range []struct{ key, name string }{
		{"auto", "Automático"}, {"light", "Claro"}, {"dark", "Oscuro"},
	} {
		btn := gtkui.NewButtonWithLabel(theme.name)
		btn.ConnectClicked(func() { a.applyTheme(theme.key) })
		row.Append(btn)
	}
	inner.Append(row)

	resetBtn := gtkui.NewButtonWithLabel("Restablecer valores predeterminados")
	resetBtn.ConnectClicked(func() {
		a.refreshSecs = defaultRefreshSecs
		a.tickCount = 0
		a.cfgIntervalLabel.SetText(fmt.Sprintf("Intervalo de actualización: cada %d s", defaultRefreshSecs))
		a.cfgAuto.SetActive(true)
		a.paused = false
		a.applyTheme("auto")
	})
	inner.Append(resetBtn)

	note := newLabel("Notificaciones, retención de historial, unidades de velocidad y preferencias de exportación llegarán en fases siguientes; consulta DEVELOPMENT_PROGRESS.md.", "dim")
	note.SetWrap(true)
	inner.Append(note)
	box.Append(frame)

	return box
}
