// modules/app/hostpos_diag.go
// HostPOS WiFi diagnostics tab: hardware capabilities, services, permissions and repair hints.
// Used by hostpos.go; depends on hotspot, gtkui and the HostPOS UI helpers.
package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

// hpDiagUI holds the widgets of the diagnostics tab.
type hpDiagUI struct {
	compat      *gtkui.Label
	summary     *gtkui.Label
	osInfo      *gtkui.Label
	services    *gtkui.Label
	adapters    *gtkui.Label
	features    *gtkui.Box
	notes       *gtkui.Label
	suggestions *gtkui.Label
	sig         string
}

// buildDiagnosticsTab creates the system diagnostics card and re-detection action.
func (hp *hostposPage) buildDiagnosticsTab() *gtkui.Box {
	page := sectionBox()
	d := &hp.diag
	top := titledCard(hp.a.htr("Diagnóstico de hardware y sistema", "Hardware and system diagnostics"))
	row := gtkui.NewBox(false, 10)
	d.compat = newLabel("—", "badge")
	row.Append(d.compat)
	redetect := gtkui.NewButtonWithLabel(hp.a.htr("Volver a detectar hardware", "Detect hardware again"))
	redetect.SetTooltipText(hp.a.htr("Repite la detección de adaptadores, controladores y servicios sin reiniciar HostPOS",
		"Re-runs adapter, driver and service detection without restarting HostPOS"))
	redetect.ConnectClicked(func() {
		hp.run(hp.a.htr("Detección de hardware actualizada.", "Hardware detection refreshed."), func(ctx context.Context) error {
			_, err := hp.svc.DetectHardware(ctx)
			return err
		})
	})
	row.Append(redetect)
	top.Append(row)
	d.summary = newWrapLabel("", "dim")
	top.Append(d.summary)
	d.osInfo = newWrapLabel("", "")
	top.Append(d.osInfo)
	top.Append(newLabel(hp.a.htr("Servicios y herramientas detectados", "Detected services and tools"), "section-title"))
	d.services = newWrapLabel("", "dim")
	top.Append(d.services)
	top.Append(newLabel(hp.a.htr("Adaptadores WiFi detectados", "Detected WiFi adapters"), "section-title"))
	d.adapters = newWrapLabel("", "")
	top.Append(d.adapters)
	page.Append(top)

	featCard := titledCard(hp.a.htr("Capacidades y estado de compatibilidad", "Capabilities and compatibility state"))
	featCard.Append(newWrapLabel(hp.a.htr("Cada función muestra si está disponible, no soportada, requiere permisos, requiere configuración adicional o no está disponible temporalmente.",
		"Each feature shows whether it is available, unsupported, requires permissions, requires additional configuration or is temporarily unavailable."), "dim"))
	d.features = gtkui.NewBox(true, 4)
	featCard.Append(d.features)
	page.Append(featCard)

	hints := titledCard(hp.a.htr("Errores, advertencias y posibles soluciones", "Errors, warnings and possible solutions"))
	d.notes = newWrapLabel("", "bad")
	hints.Append(d.notes)
	d.suggestions = newWrapLabel("", "dim")
	hints.Append(d.suggestions)
	hints.Append(newWrapLabel(hp.a.htr("Las soluciones son orientativas: HostPOS no modifica permisos ni instala servicios automáticamente.",
		"The hints are advisory: HostPOS never changes permissions or installs services by itself."), "dim"))
	page.Append(hints)
	return page
}

func compatLabel(hp *hostposPage, c string) string {
	switch c {
	case "available":
		return hp.a.htr("Compatible", "Compatible")
	case "partial":
		return hp.a.htr("Compatible parcialmente (faltan servicios o permisos)", "Partially compatible (missing services or permissions)")
	case "unsupported":
		return hp.a.htr("No compatible", "Not compatible")
	}
	return hp.a.htr("Desconocido", "Unknown")
}

// applyDiagnostics renders the capability report and suggestions.
func (hp *hostposPage) applyDiagnostics() {
	d := &hp.diag
	if d.features == nil {
		return
	}
	c := hp.snap.Caps
	state := "bad"
	if c.Compatibility == "available" {
		state = "ok"
	} else if c.Compatibility == "partial" {
		state = "accent"
	}
	d.compat.SetText(hp.a.htr("Compatibilidad: %s", "Compatibility: %s", compatLabel(hp, c.Compatibility)))
	d.compat.RemoveCSSClass("ok")
	d.compat.RemoveCSSClass("accent")
	d.compat.RemoveCSSClass("bad")
	d.compat.AddCSSClass(state)
	lines := []string{}
	if hp.snap.LastError != "" {
		lines = append(lines, hp.a.htr("Último error: ", "Last error: ")+hp.snap.LastError)
	}
	if hp.snap.Err != "" {
		lines = append(lines, hp.a.htr("Error de refresco: ", "Refresh error: ")+hp.snap.Err)
	}
	if hp.snap.Status.LastError != "" {
		lines = append(lines, hp.a.htr("Error del backend: ", "Backend error: ")+hp.snap.Status.LastError)
	}
	if len(lines) == 0 {
		lines = append(lines, hp.a.htr("Sin errores activos en la última detección.", "No active errors in the latest detection."))
	}
	d.summary.SetText(strings.Join(lines, "\n"))
	priv := hp.a.htr("No (se requiere root o sudo sin contraseña)", "No (root or passwordless sudo required)")
	if c.IsRoot {
		priv = hp.a.htr("Sí (root)", "Yes (root)")
	} else if c.PasswordlessSudo || c.CanPrivilege {
		priv = hp.a.htr("Sí (sudo sin contraseña)", "Yes (passwordless sudo)")
	}
	backend := hp.a.htr("hostapd", "hostapd")
	if c.Backend == hotspot.BackendNetworkManager {
		backend = hp.a.htr("NetworkManager (modo compartido, sin sudo para el AP básico)",
			"NetworkManager (shared mode, no sudo for the basic AP)")
		if priv == hp.a.htr("No (se requiere root o sudo sin contraseña)", "No (root or passwordless sudo required)") {
			priv = hp.a.htr("No hace falta para el AP básico (NetworkManager sin sudo); opcional para funciones avanzadas",
				"Not required for the basic AP (NetworkManager without sudo); optional for advanced features")
		}
	} else if c.Backend == "" {
		backend = hp.a.htr("no disponible", "unavailable")
	}
	d.osInfo.SetText(hp.a.htr("Sistema operativo: %s %s\nKernel: %s\nBackend activo: %s\nPrivilegios administrativos: %s\nDetección: %s",
		"Operating system: %s %s\nKernel: %s\nActive backend: %s\nAdministrative privileges: %s\nDetected at: %s",
		c.OS, "", c.Kernel, backend, priv, c.DetectedAt.Format("2006-01-02 15:04:05")))
	var svc strings.Builder
	toolOrder := []string{"hostapd", "hostapd_cli", "dnsmasq", "iw", "tc", "nft", "ip", "nmcli"}
	for _, name := range toolOrder {
		t := c.Tools[name]
		stateText := hp.a.htr("no encontrado", "not found")
		if t.Found {
			stateText = t.Path
			if t.Version != "" {
				stateText += " (" + t.Version + ")"
			}
		}
		fmt.Fprintf(&svc, "• %s: %s\n", name, stateText)
	}
	for _, name := range []string{"hostapd", "dnsmasq", "NetworkManager"} {
		if st, ok := c.Services[name]; ok && st != "" {
			fmt.Fprintf(&svc, "• servicio %s: %s\n", name, st)
		}
	}
	d.services.SetText(strings.TrimRight(svc.String(), "\n"))
	var ad strings.Builder
	if len(c.Adapters) == 0 {
		ad.WriteString(hp.a.htr("No se ha detectado ningún adaptador inalámbrico.", "No wireless adapter detected."))
	}
	for _, a := range c.Adapters {
		fmt.Fprintf(&ad, "• %s (%s) — %s %s · chipset %s\n", a.Name, a.PHY, dashIfEmpty(a.Vendor), dashIfEmpty(a.Model), dashIfEmpty(a.Chipset))
		fmt.Fprintf(&ad, "  %s %s · %s %s · %s %s · %s %s\n", hp.a.htr("Controlador:", "Driver:"), a.Driver, hp.a.htr("Versión:", "Version:"), a.DriverVersion,
			hp.a.htr("Estado:", "State:"), a.State, hp.a.htr("Tipo:", "Type:"), dashIfEmpty(a.InterfaceType))
		fmt.Fprintf(&ad, "  %s %s · %s %s · %s %s · %s %d\n", hp.a.htr("Modos:", "Modes:"), strings.Join(a.SupportedModes, ", "),
			hp.a.htr("AP:", "AP:"), yesNo(a.SupportsAP, hp), hp.a.htr("Dual Band:", "Dual Band:"), yesNo(a.SupportsDualBand, hp),
			hp.a.htr("Interfaces AP máx.:", "Max AP interfaces:"), a.MaxAPInterfaces)
		for _, b := range a.Bands {
			usable := 0
			for _, ch := range b.Channels {
				if !ch.Disabled && !ch.NoIR {
					usable++
				}
			}
			fmt.Fprintf(&ad, "  %s %s GHz: %s %v · %s %v · %d/%d %s\n", hp.a.htr("Banda", "Band"), b.Band,
				hp.a.htr("Anchos:", "Widths:"), b.WidthsMHz, hp.a.htr("Estándares:", "Standards:"), b.Standards,
				usable, len(b.Channels), hp.a.htr("canales utilizables", "usable channels"))
		}
	}
	d.adapters.SetText(strings.TrimRight(ad.String(), "\n"))

	sig := fmt.Sprintf("%v|%v|%v", c.DetectedAt.UnixNano(), c.Features, c.Adapters)
	if sig != d.sig {
		d.sig = sig
		for _, child := range d.features.Children() {
			d.features.Remove(child)
		}
		for _, a := range c.Adapters {
			d.features.Append(newLabel(hp.a.htr("Adaptador %s", "Adapter %s", a.Name), "section-title"))
			keys := []string{hotspot.FeatAP, hotspot.FeatBand24, hotspot.FeatBand5, hotspot.FeatDualBand, "wpa2", "wpa3", "mixed", hotspot.FeatTxPower,
				hotspot.FeatClientIsolation, hotspot.FeatRSSI, hotspot.FeatAccessControl, hotspot.FeatDHCP, hotspot.FeatBandwidthLimit}
			for _, k := range keys {
				f := hotspot.AdapterFeature(c, a, k)
				d.features.Append(hp.featureRow(hp.featureName(k), f))
			}
		}
		d.features.Append(newLabel(hp.a.htr("Sistema", "System"), "section-title"))
		for _, k := range []string{hotspot.FeatHostapd, hotspot.FeatDNSMasq, hotspot.FeatNftables, hotspot.FeatTC, hotspot.FeatIW,
			hotspot.FeatPrivileges, hotspot.FeatMultiAdapter, hotspot.FeatNetworkManager} {
			d.features.Append(hp.featureRow(hp.featureName(k), c.Feature(k)))
		}
	}
	var warnings []string
	warnings = append(warnings, c.Warnings...)
	if len(warnings) == 0 {
		d.notes.SetText(hp.a.htr("Sin advertencias detectadas.", "No warnings detected."))
	} else {
		d.notes.SetText("• " + strings.Join(warnings, "\n• "))
	}
	if len(c.Suggestions) == 0 {
		d.suggestions.SetText(hp.a.htr("No hay acciones correctivas pendientes.", "No pending corrective actions."))
	} else {
		d.suggestions.SetText("• " + strings.Join(c.Suggestions, "\n• "))
	}
}

func (hp *hostposPage) featureName(k string) string {
	switch k {
	case hotspot.FeatAP:
		return hp.a.htr("Modo Access Point (AP)", "Access Point (AP) mode")
	case hotspot.FeatBand24:
		return hp.a.htr("Banda 2.4 GHz", "2.4 GHz band")
	case hotspot.FeatBand5:
		return hp.a.htr("Banda 5 GHz", "5 GHz band")
	case hotspot.FeatDualBand:
		return "Dual Band"
	case "wpa2":
		return "WPA2-Personal"
	case "wpa3":
		return "WPA3-Personal"
	case "mixed":
		return hp.a.htr("WPA2/WPA3 Mixto", "WPA2/WPA3 Mixed")
	case hotspot.FeatTxPower:
		return hp.a.htr("Potencia de transmisión configurable", "Configurable transmit power")
	case hotspot.FeatClientIsolation:
		return hp.a.htr("Aislamiento de clientes", "Client isolation")
	case hotspot.FeatRSSI:
		return hp.a.htr("Información RSSI", "RSSI information")
	case hotspot.FeatAccessControl:
		return hp.a.htr("Control de acceso de clientes", "Client access control")
	case hotspot.FeatDHCP:
		return hp.a.htr("Servidor DHCP", "DHCP server")
	case hotspot.FeatBandwidthLimit:
		return hp.a.htr("Limitación de ancho de banda", "Bandwidth limiting")
	case hotspot.FeatHostapd:
		return "hostapd"
	case hotspot.FeatDNSMasq:
		return "dnsmasq"
	case hotspot.FeatNftables:
		return "nftables"
	case hotspot.FeatTC:
		return hp.a.htr("tc (iproute2)", "tc (iproute2)")
	case hotspot.FeatIW:
		return "iw"
	case hotspot.FeatPrivileges:
		return hp.a.htr("Permisos administrativos", "Administrative privileges")
	case hotspot.FeatMultiAdapter:
		return hp.a.htr("Múltiples adaptadores WiFi", "Multiple WiFi adapters")
	case hotspot.FeatNetworkManager:
		return "NetworkManager"
	case hotspot.FeatOpen:
		return hp.a.htr("Red abierta", "Open network")
	}
	return k
}

func (hp *hostposPage) featureRow(name string, f hotspot.Feature) *gtkui.Box {
	row := gtkui.NewBox(false, 8)
	n := newLabel(name, "")
	n.SetSizeRequest(290, -1)
	row.Append(n)
	st := newLabel(hp.stateLabel(f), featureClass(f))
	st.SetSizeRequest(180, -1)
	row.Append(st)
	detail := f.Detail
	if detail == "" {
		detail = "—"
	}
	d := newLabel(detail, "dim")
	d.SetHExpand(true)
	d.SetWrap(true)
	row.Append(d)
	return row
}
