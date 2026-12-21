// modules/app/text_es.go
// Spanish display texts for the native GUI: relative times, event and severity titles.
// Used by the window sections; depends on modules/domain and the standard library.
package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// relativeES renders "hace X" for the span between t and now, in Spanish.
func relativeES(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Second:
		return "ahora mismo"
	case d < time.Minute:
		secs := int(d.Seconds())
		if secs == 1 {
			return "hace 1 segundo"
		}
		return fmt.Sprintf("hace %d segundos", secs)
	case d < time.Hour:
		mins := int(d.Minutes())
		if mins == 1 {
			return "hace 1 minuto"
		}
		return fmt.Sprintf("hace %d minutos", mins)
	case d < 24*time.Hour:
		n := int(d.Hours())
		if n == 1 {
			return "hace 1 hora"
		}
		return fmt.Sprintf("hace %d horas", n)
	default:
		n := int(d.Hours() / 24)
		if n == 1 {
			return "hace 1 día"
		}
		return fmt.Sprintf("hace %d días", n)
	}
}

// dateTimeES renders t in local time as "dd/mm/aaaa hh:mm".
func dateTimeES(t time.Time) string {
	return t.Local().Format("02/01/2006 15:04")
}

// decimalES formats v with one decimal and a comma, as customary in Spanish.
func decimalES(v float64) string {
	return strings.ReplaceAll(fmt.Sprintf("%.1f", v), ".", ",")
}

// eventTitleES maps a stored event type to a friendly Spanish title. Unknown
// types are shown as stored.
func eventTitleES(typ string) string {
	switch typ {
	case "internet_down":
		return "Sin conexión a internet"
	case "high_latency":
		return "Latencia alta"
	case "dns_failure":
		return "Fallo de DNS"
	case "device_new", "device_appeared":
		return "Dispositivo detectado"
	case "device_disappeared":
		return "Dispositivo desconectado"
	case "public_ip_changed":
		return "Cambio de IP pública"
	case "link_down":
		return "Enlace caído"
	case "link_flap":
		return "Enlace inestable"
	}
	return typ
}

// severityTitleES maps a stored severity to its Spanish title.
func severityTitleES(sev string) string {
	switch sev {
	case "info":
		return "Información"
	case "warning":
		return "Aviso"
	case "error":
		return "Error"
	case "critical":
		return "Crítico"
	}
	return sev
}

// joinNonEmpty joins the non-empty parts with sep.
func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// ifaceDetailES renders the state, MAC, MTU and addresses of an interface.
// A nil info gives "".
func ifaceDetailES(info *domain.InterfaceInfo) string {
	if info == nil {
		return ""
	}
	state := "Desactivada"
	switch {
	case info.Up && info.Running:
		state = "Activa"
	case info.Up:
		state = "Sin enlace"
	}
	mac := ""
	if info.MAC != "" {
		mac = "MAC " + info.MAC
	}
	head := joinNonEmpty(" · ", state, mac, fmt.Sprintf("MTU %d", info.MTU))
	return joinNonEmpty("\n", head, strings.Join(info.Addrs, ", "))
}
