// modules/app/hostpos_network.go
// HostPOS WiFi network tab: IPv4/DHCP settings and persistent DHCP reservations.
// Used by hostpos.go; depends on hotspot, gtkui and the HostPOS UI helpers.
package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

// hpNetworkUI holds the widgets of the network and DHCP tab.
type hpNetworkUI struct {
	dirty      bool
	populating bool
	gw         *gtkui.Entry
	mask       *gtkui.Entry
	start      *gtkui.Entry
	end        *gtkui.Entry
	lease      *gtkui.Entry
	dns1       *gtkui.Entry
	dns2       *gtkui.Entry
	status     *gtkui.Label
	resMAC     *gtkui.Entry
	resIP      *gtkui.Entry
	resName    *gtkui.Entry
	resStatus  *gtkui.Label
	list       *gtkui.Box
	empty      *gtkui.Label
	sig        string
}

func (hp *hostposPage) netChanged() {
	if !hp.net.populating {
		hp.net.dirty = true
	}
}

// buildNetworkTab creates the DHCP configuration and reservation cards.
func (hp *hostposPage) buildNetworkTab() *gtkui.Box {
	page := sectionBox()
	page.Append(hp.buildDHCPCard())
	page.Append(hp.buildReservationCard())
	return page
}

func (hp *hostposPage) buildDHCPCard() *gtkui.Box {
	card := titledCard(hp.a.htr("Configuración IP y servidor DHCP", "IP and DHCP server settings"))
	hp.net.status = newWrapLabel("", "dim")
	card.Append(hp.net.status)
	mk := func(text string) *gtkui.Entry {
		e := gtkui.NewEntry("")
		e.SetPlaceholder(text)
		e.ConnectChanged(hp.netChanged)
		return e
	}
	hp.net.gw = mk("192.168.50.1")
	hp.net.mask = mk("255.255.255.0")
	hp.net.start = mk("192.168.50.10")
	hp.net.end = mk("192.168.50.200")
	hp.net.lease = mk("720")
	hp.net.dns1 = mk("1.1.1.1")
	hp.net.dns2 = mk("8.8.8.8")
	for _, f := range []struct {
		label string
		w     gtkui.Widgetter
	}{
		{hp.a.htr("IP del Gateway", "Gateway IP"), hp.net.gw},
		{hp.a.htr("Máscara de subred", "Subnet mask"), hp.net.mask},
		{hp.a.htr("Inicio del rango DHCP", "DHCP range start"), hp.net.start},
		{hp.a.htr("Fin del rango DHCP", "DHCP range end"), hp.net.end},
		{hp.a.htr("Tiempo de concesión (minutos)", "Lease time (minutes)"), hp.net.lease},
		{hp.a.htr("DNS primario", "Primary DNS"), hp.net.dns1},
		{hp.a.htr("DNS secundario", "Secondary DNS"), hp.net.dns2},
	} {
		hp.addFieldRow(card, f.label, f.w)
	}
	row := gtkui.NewBox(false, 8)
	save := gtkui.NewButtonWithLabel(hp.a.htr("Guardar DHCP", "Save DHCP"))
	save.ConnectClicked(func() {
		cfg, err := hp.readDHCPForm()
		if err != nil {
			hp.setNotice(err.Error(), "bad")
			return
		}
		hp.runCfg(hp.a.htr("Configuración DHCP guardada.", "DHCP settings saved."), func(ctx context.Context) error {
			res, err := hp.svc.DHCP.Save(ctx, &cfg, cfg.DHCP)
			if err != nil {
				if len(res.Errors) > 0 {
					return fmt.Errorf("%s", strings.Join(res.Errors, "; "))
				}
				return err
			}
			if !res.OK() {
				return fmt.Errorf("%s", strings.Join(res.Errors, "; "))
			}
			return nil
		}, func() { hp.net.dirty = false })
	})
	apply := hp.confirmButton(hp.a.htr("Aplicar configuración DHCP", "Apply DHCP settings"), func() {
		cfg, err := hp.readDHCPForm()
		if err != nil {
			hp.setNotice(err.Error(), "bad")
			return
		}
		hp.runCfg(hp.a.htr("Configuración DHCP aplicada.", "DHCP settings applied."), func(ctx context.Context) error {
			res, err := hp.svc.DHCP.Save(ctx, &cfg, cfg.DHCP)
			if err != nil {
				return err
			}
			if !res.OK() {
				return fmt.Errorf("%s", strings.Join(res.Errors, "; "))
			}
			return hp.svc.DHCP.Apply(ctx, cfg)
		}, func() { hp.net.dirty = false })
	})
	row.Append(save)
	row.Append(apply)
	card.Append(row)
	return card
}

func (hp *hostposPage) buildReservationCard() *gtkui.Box {
	card := titledCard(hp.a.htr("Reservas DHCP (MAC ↔ IP)", "DHCP reservations (MAC ↔ IP)"))
	hp.net.resMAC = gtkui.NewEntry("")
	hp.net.resMAC.SetPlaceholder("AA:BB:CC:DD:EE:FF")
	hp.net.resIP = gtkui.NewEntry("")
	hp.net.resIP.SetPlaceholder("192.168.50.20")
	hp.net.resName = gtkui.NewEntry("")
	hp.net.resName.SetPlaceholder(hp.a.htr("Nombre del dispositivo", "Device name"))
	hp.addFieldRow(card, "MAC", hp.net.resMAC)
	hp.addFieldRow(card, "IP", hp.net.resIP)
	hp.addFieldRow(card, hp.a.htr("Nombre", "Name"), hp.net.resName)
	row := gtkui.NewBox(false, 8)
	add := gtkui.NewButtonWithLabel(hp.a.htr("Guardar reserva", "Save reservation"))
	add.ConnectClicked(func() {
		cfg := hp.cfgCopy()
		res := hotspot.Reservation{MAC: strings.TrimSpace(hp.net.resMAC.GetText()), IP: strings.TrimSpace(hp.net.resIP.GetText()), Name: strings.TrimSpace(hp.net.resName.GetText())}
		hp.run(hp.a.htr("Reserva DHCP guardada.", "DHCP reservation saved."), func(ctx context.Context) error {
			out, err := hp.svc.DHCP.SaveReservation(ctx, cfg, res)
			if err != nil {
				if len(out.Errors) > 0 {
					return fmt.Errorf("%s", strings.Join(out.Errors, "; "))
				}
				return err
			}
			if !out.OK() {
				return fmt.Errorf("%s", strings.Join(out.Errors, "; "))
			}
			return nil
		})
	})
	clear := gtkui.NewButtonWithLabel(hp.a.htr("Limpiar", "Clear"))
	clear.ConnectClicked(func() {
		hp.net.resMAC.SetText("")
		hp.net.resIP.SetText("")
		hp.net.resName.SetText("")
	})
	row.Append(add)
	row.Append(clear)
	card.Append(row)
	hp.net.resStatus = newWrapLabel("", "dim")
	card.Append(hp.net.resStatus)
	hp.net.empty = newWrapLabel("", "dim")
	card.Append(hp.net.empty)
	hp.net.list = gtkui.NewBox(true, 8)
	card.Append(hp.net.list)
	return card
}

// readDHCPForm reads the DHCP widgets into a full configuration copy.
func (hp *hostposPage) readDHCPForm() (hotspot.Config, error) {
	cfg := hp.cfgCopy()
	lease, err := atoiField(hp.a.htr("tiempo de concesión", "lease time"), hp.net.lease.GetText())
	if err != nil {
		return cfg, err
	}
	cfg.DHCP = hotspot.DHCPConfig{
		Gateway:      strings.TrimSpace(hp.net.gw.GetText()),
		SubnetMask:   strings.TrimSpace(hp.net.mask.GetText()),
		RangeStart:   strings.TrimSpace(hp.net.start.GetText()),
		RangeEnd:     strings.TrimSpace(hp.net.end.GetText()),
		LeaseMinutes: lease,
		DNS1:         strings.TrimSpace(hp.net.dns1.GetText()),
		DNS2:         strings.TrimSpace(hp.net.dns2.GetText()),
	}
	return cfg, nil
}

// applyNetwork renders DHCP status and the reservation list.
func (hp *hostposPage) applyNetwork() {
	n := &hp.net
	if n.gw == nil {
		return
	}
	if !n.dirty {
		n.populating = true
		d := hp.snap.Config.DHCP
		n.gw.SetText(d.Gateway)
		n.mask.SetText(d.SubnetMask)
		n.start.SetText(d.RangeStart)
		n.end.SetText(d.RangeEnd)
		n.lease.SetText(strconv.Itoa(d.LeaseMinutes))
		n.dns1.SetText(d.DNS1)
		n.dns2.SetText(d.DNS2)
		n.populating = false
	}
	feat := hp.svc.DHCP.Feature()
	var notes []string
	if hp.snap.Caps.Backend == hotspot.BackendNetworkManager {
		notes = append(notes, hp.a.htr(
			"DHCP compartido de NetworkManager: %s — %s",
			"NetworkManager shared DHCP: %s — %s", hp.stateLabel(feat), dashIfEmpty(feat.Detail)))
		notes = append(notes, hp.a.htr(
			"NetworkManager usa el DNS del sistema y no admite reservas DHCP; esos campos solo se aplican con hostapd + dnsmasq.",
			"NetworkManager uses the system DNS and does not support DHCP reservations; those fields require hostapd + dnsmasq."))
	} else {
		notes = append(notes, hp.a.htr("dnsmasq: %s — %s", "dnsmasq: %s — %s", hp.stateLabel(feat), dashIfEmpty(feat.Detail)))
	}
	cfg := hp.snap.Config
	notes = append(notes, hp.a.htr("Red: %s/%s · Pool %s–%s · Concesión %d min",
		"Network: %s/%s · Pool %s–%s · Lease %d min", cfg.DHCP.Gateway, cfg.DHCP.SubnetMask, cfg.DHCP.RangeStart, cfg.DHCP.RangeEnd, cfg.DHCP.LeaseMinutes))
	if hp.snap.Status.LastError != "" {
		notes = append(notes, hp.a.htr("Error del sistema: ", "System error: ")+hp.snap.Status.LastError)
	}
	n.status.SetText(strings.Join(notes, "\n"))

	var sig strings.Builder
	for _, r := range hp.view.reservations {
		fmt.Fprintf(&sig, "%s|%s|%s|%d;", r.MAC, r.IP, r.Name, r.CreatedAt.Unix())
	}
	sig.WriteString(hp.a.htr("|sin-reservas", "|no-reservations"))
	if sig.String() == n.sig {
		return
	}
	n.sig = sig.String()
	for _, child := range n.list.Children() {
		n.list.Remove(child)
	}
	n.empty.SetText(hp.a.htr("No hay reservas DHCP. Asocia una IP fija a la MAC de un dispositivo.",
		"No DHCP reservations yet. Bind a fixed IP to a device MAC."))
	if len(hp.view.reservations) == 0 {
		n.empty.SetVisible(true)
		n.resStatus.SetText("")
		return
	}
	n.empty.SetVisible(false)
	n.resStatus.SetText(hp.a.htr("Reservas activas: %d. Las IP reservadas no pueden repetirse ni coincidir con el gateway.",
		"Active reservations: %d. Reserved IPs cannot repeat or match the gateway.", len(hp.view.reservations)))
	for _, r := range hp.view.reservations {
		r := r
		row := gtkui.NewBox(true, 4)
		row.AddCSSClass("card")
		top := gtkui.NewBox(false, 8)
		title := fmt.Sprintf("%s · %s", r.IP, r.MAC)
		if r.Name != "" {
			title += " · " + r.Name
		}
		top.Append(newWrapLabel(title, "row-title"))
		buttons := gtkui.NewBox(false, 6)
		edit := gtkui.NewButtonWithLabel(hp.a.htr("Editar", "Edit"))
		edit.ConnectClicked(func() {
			n.resMAC.SetText(r.MAC)
			n.resIP.SetText(r.IP)
			n.resName.SetText(r.Name)
			hp.setNotice(hp.a.htr("Edita los datos y pulsa Guardar reserva para actualizarla.",
				"Edit the fields and click Save reservation to update it."), "dim")
		})
		del := hp.confirmButton(hp.a.htr("Eliminar", "Delete"), func() {
			hp.run(hp.a.htr("Reserva eliminada.", "Reservation deleted."), func(ctx context.Context) error {
				return hp.svc.DHCP.DeleteReservation(ctx, r.MAC)
			})
		})
		buttons.Append(edit)
		buttons.Append(del)
		row.Append(top)
		info := fmt.Sprintf("%s · %s", hp.a.htr("Registrada", "Created"), r.CreatedAt.Format("2006-01-02 15:04"))
		row.Append(newLabel(info, "dim"))
		row.Append(buttons)
		n.list.Append(row)
	}
	_ = time.Now
}
