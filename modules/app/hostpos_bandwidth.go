// modules/app/hostpos_bandwidth.go
// HostPOS WiFi bandwidth tab: global limits, per-device profiles and real tc enforcement.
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

// hpBandwidthUI holds the widgets of the speed and traffic tab.
type hpBandwidthUI struct {
	dirty       bool
	populating  bool
	enabled     *gtkui.CheckButton
	down        *gtkui.Entry
	up          *gtkui.Entry
	quota       *gtkui.Entry
	status      *gtkui.Label
	devDrop     *gtkui.DropDown
	devVals     []string
	devLabels   []string
	limMAC      *gtkui.Entry
	limProfile  *gtkui.DropDown
	limDown     *gtkui.Entry
	limUp       *gtkui.Entry
	limDaily    *gtkui.Entry
	limMonthly  *gtkui.Entry
	profileVals []string
	limHint     *gtkui.Label
	list        *gtkui.Box
	empty       *gtkui.Label
	sig         string
}

func (hp *hostposPage) bwChanged() {
	if !hp.bw.populating {
		hp.bw.dirty = true
	}
}

func (hp *hostposPage) profileLabel(p string) string {
	switch p {
	case hotspot.ProfileNone:
		return hp.a.htr("Sin límite", "No limit")
	case hotspot.ProfileLow:
		return hp.a.htr("Bajo consumo (1/0.5 Mbit/s)", "Low usage (1/0.5 Mbit/s)")
	case hotspot.ProfileNormal:
		return hp.a.htr("Normal (4/2 Mbit/s)", "Normal (4/2 Mbit/s)")
	case hotspot.ProfileHigh:
		return hp.a.htr("Alto rendimiento (20/8 Mbit/s)", "High performance (20/8 Mbit/s)")
	case hotspot.ProfileCustom:
		return hp.a.htr("Personalizado", "Custom")
	}
	return p
}

// buildBandwidthTab creates the global limits, per-device limits and active limits cards.
func (hp *hostposPage) buildBandwidthTab() *gtkui.Box {
	page := sectionBox()
	b := &hp.bw

	glob := titledCard(hp.a.htr("Límites globales de velocidad y tráfico", "Global speed and traffic limits"))
	b.status = newWrapLabel("", "dim")
	glob.Append(b.status)
	b.enabled = gtkui.NewCheckButtonWithLabel(hp.a.htr("Activar limitaciones de ancho de banda", "Enable bandwidth limits"))
	b.enabled.ConnectToggled(hp.bwChanged)
	glob.Append(b.enabled)
	mk := func(ph string) *gtkui.Entry {
		e := gtkui.NewEntry("")
		e.SetPlaceholder(ph)
		e.ConnectChanged(hp.bwChanged)
		return e
	}
	b.down = mk("kbit/s (0 = sin límite)")
	b.up = mk("kbit/s (0 = sin límite)")
	b.quota = mk(hp.a.htr("GiB al mes (0 = sin cuota)", "GiB per month (0 = no quota)"))
	hp.addFieldRow(glob, hp.a.htr("Descarga máxima global (kbit/s)", "Global max download (kbit/s)"), b.down)
	hp.addFieldRow(glob, hp.a.htr("Subida máxima global (kbit/s)", "Global max upload (kbit/s)"), b.up)
	hp.addFieldRow(glob, hp.a.htr("Cuota global de tráfico (GiB/mes)", "Global traffic quota (GiB/month)"), b.quota)
	row := gtkui.NewBox(false, 8)
	save := gtkui.NewButtonWithLabel(hp.a.htr("Guardar límites", "Save limits"))
	save.ConnectClicked(func() {
		cfg, err := hp.readBandwidthForm()
		if err != nil {
			hp.setNotice(err.Error(), "bad")
			return
		}
		hp.runCfg(hp.a.htr("Límites de velocidad guardados.", "Speed limits saved."), func(ctx context.Context) error {
			res, err := hp.svc.Bandwidth.Save(ctx, &cfg, cfg.Bandwidth)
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
		}, func() { b.dirty = false })
	})
	apply := hp.confirmButton(hp.a.htr("Aplicar límites al sistema (tc)", "Apply limits to system (tc)"), func() {
		cfg, err := hp.readBandwidthForm()
		if err != nil {
			hp.setNotice(err.Error(), "bad")
			return
		}
		hp.runCfg(hp.a.htr("Límites aplicados mediante tc.", "Limits applied with tc."), func(ctx context.Context) error {
			res, err := hp.svc.Bandwidth.Save(ctx, &cfg, cfg.Bandwidth)
			if err != nil {
				return err
			}
			if !res.OK() {
				return fmt.Errorf("%s", strings.Join(res.Errors, "; "))
			}
			return hp.svc.Bandwidth.Apply(ctx, cfg)
		}, func() { b.dirty = false })
	})
	row.Append(save)
	row.Append(apply)
	glob.Append(row)
	glob.Append(newWrapLabel(hp.a.htr("Los límites se aplican con tc (iproute2): descarga mediante HTB en la interfaz del hotspot y subida mediante policía de tráfico (policing) en ingress. Requiere privilegios.",
		"Limits are enforced with tc (iproute2): download through HTB on the hotspot interface and upload through ingress policing. Requires privileges."), "dim"))
	page.Append(glob)

	dev := titledCard(hp.a.htr("Límites individuales por dispositivo", "Per-device limits"))
	b.devDrop = gtkui.NewDropDown([]string{"—"})
	b.devDrop.ConnectSelected(func() {
		i := b.devDrop.Selected()
		if i >= 0 && i < len(b.devVals) {
			b.limMAC.SetText(b.devVals[i])
		}
	})
	hp.addFieldRow(dev, hp.a.htr("Dispositivo conocido", "Known device"), b.devDrop)
	b.limMAC = gtkui.NewEntry("")
	b.limMAC.SetPlaceholder("AA:BB:CC:DD:EE:FF")
	hp.addFieldRow(dev, "MAC", b.limMAC)
	b.limProfile = gtkui.NewDropDown([]string{"—"})
	b.profileVals = []string{hotspot.ProfileNone, hotspot.ProfileLow, hotspot.ProfileNormal, hotspot.ProfileHigh, hotspot.ProfileCustom}
	b.limProfile.SetItems(labelsFor(b.profileVals, hp.profileLabel))
	b.limProfile.ConnectSelected(func() { hp.applyProfileSelection() })
	hp.addFieldRow(dev, hp.a.htr("Perfil", "Profile"), b.limProfile)
	b.limDown = gtkui.NewEntry("")
	b.limDown.SetPlaceholder("kbit/s")
	b.limUp = gtkui.NewEntry("")
	b.limUp.SetPlaceholder("kbit/s")
	b.limDaily = gtkui.NewEntry("")
	b.limDaily.SetPlaceholder("MiB/día")
	b.limMonthly = gtkui.NewEntry("")
	b.limMonthly.SetPlaceholder("MiB/mes")
	hp.addFieldRow(dev, hp.a.htr("Descarga máxima (kbit/s)", "Max download (kbit/s)"), b.limDown)
	hp.addFieldRow(dev, hp.a.htr("Subida máxima (kbit/s)", "Max upload (kbit/s)"), b.limUp)
	hp.addFieldRow(dev, hp.a.htr("Límite diario (MiB)", "Daily limit (MiB)"), b.limDaily)
	hp.addFieldRow(dev, hp.a.htr("Límite mensual (MiB)", "Monthly limit (MiB)"), b.limMonthly)
	b.limHint = newWrapLabel("", "dim")
	dev.Append(b.limHint)
	lrow := gtkui.NewBox(false, 8)
	ladd := gtkui.NewButtonWithLabel(hp.a.htr("Guardar límite del dispositivo", "Save device limit"))
	ladd.ConnectClicked(func() {
		limit, err := hp.readLimitForm()
		if err != nil {
			hp.setNotice(err.Error(), "bad")
			return
		}
		hp.runCfg(hp.a.htr("Límite individual guardado.", "Device limit saved."), func(ctx context.Context) error {
			cfg := hp.cfgCopy()
			res, err := hp.svc.Bandwidth.SaveLimit(ctx, &cfg, limit)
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
		}, func() { b.dirty = false })
	})
	lclear := gtkui.NewButtonWithLabel(hp.a.htr("Limpiar campos", "Clear fields"))
	lclear.ConnectClicked(func() {
		b.limMAC.SetText("")
		b.limProfile.SetSelected(0)
		hp.applyProfileSelection()
		b.limHint.SetText("")
	})
	lrow.Append(ladd)
	lrow.Append(lclear)
	dev.Append(lrow)
	page.Append(dev)

	active := titledCard(hp.a.htr("Límites configurados y consumo actual", "Configured limits and current usage"))
	b.empty = newWrapLabel("", "dim")
	active.Append(b.empty)
	b.list = gtkui.NewBox(true, 8)
	active.Append(b.list)
	page.Append(active)
	return page
}

// applyProfileSelection copies a preset profile into the limit fields.
func (hp *hostposPage) applyProfileSelection() {
	b := &hp.bw
	i := b.limProfile.Selected()
	if i < 0 || i >= len(b.profileVals) {
		return
	}
	profile := b.profileVals[i]
	if profile == hotspot.ProfileCustom {
		b.limHint.SetText(hp.a.htr("Perfil personalizado: edita libremente los cuatro límites.",
			"Custom profile: edit all four limits freely."))
		return
	}
	if profile == hotspot.ProfileNone {
		b.limDown.SetText("0")
		b.limUp.SetText("0")
		b.limDaily.SetText("0")
		b.limMonthly.SetText("0")
		b.limHint.SetText(hp.a.htr("Sin límite para este dispositivo.", "No limit for this device."))
		return
	}
	p, ok := hotspot.Profiles[profile]
	if !ok {
		return
	}
	b.limDown.SetText(strconv.Itoa(p.DownKbps))
	b.limUp.SetText(strconv.Itoa(p.UpKbps))
	b.limDaily.SetText(strconv.Itoa(p.DailyMiB))
	b.limMonthly.SetText(strconv.Itoa(p.MonthlyMiB))
	b.limHint.SetText(hp.a.htr("Perfil aplicado al formulario; pulsa Guardar límite del dispositivo.",
		"Profile copied to the form; click Save device limit."))
}

func (hp *hostposPage) readLimitForm() (hotspot.DeviceLimit, error) {
	b := &hp.bw
	mac, err := hotspot.NormalizeMAC(b.limMAC.GetText())
	if err != nil {
		return hotspot.DeviceLimit{}, fmt.Errorf("%s: %w", hp.a.htr("MAC inválida", "Invalid MAC"), err)
	}
	profile := hp.bw.profileVals[0]
	if i := b.limProfile.Selected(); i >= 0 && i < len(b.profileVals) {
		profile = b.profileVals[i]
	}
	var down, up, daily, monthly int
	if down, err = atoiField("descarga", b.limDown.GetText()); err != nil {
		return hotspot.DeviceLimit{}, err
	}
	if up, err = atoiField("subida", b.limUp.GetText()); err != nil {
		return hotspot.DeviceLimit{}, err
	}
	if daily, err = atoiField("límite diario", b.limDaily.GetText()); err != nil {
		return hotspot.DeviceLimit{}, err
	}
	if monthly, err = atoiField("límite mensual", b.limMonthly.GetText()); err != nil {
		return hotspot.DeviceLimit{}, err
	}
	return hotspot.DeviceLimit{MAC: mac, Profile: profile, DownKbps: down, UpKbps: up, DailyMiB: daily, MonthlyMiB: monthly}, nil
}

func (hp *hostposPage) readBandwidthForm() (hotspot.Config, error) {
	cfg := hp.cfgCopy()
	b := &hp.bw
	down, err := atoiField("descarga global", b.down.GetText())
	if err != nil {
		return cfg, err
	}
	up, err := atoiField("subida global", b.up.GetText())
	if err != nil {
		return cfg, err
	}
	quota, err := atoiField("cuota global", b.quota.GetText())
	if err != nil {
		return cfg, err
	}
	cfg.Bandwidth.Enabled = b.enabled.GetActive()
	cfg.Bandwidth.GlobalDownKbps = down
	cfg.Bandwidth.GlobalUpKbps = up
	cfg.Bandwidth.GlobalQuotaGiB = quota
	return cfg, nil
}

// applyBandwidth renders bandwidth status, limits list and the profile hint.
func (hp *hostposPage) applyBandwidth() {
	b := &hp.bw
	if b.enabled == nil {
		return
	}
	if !b.dirty {
		b.populating = true
		bw := hp.snap.Config.Bandwidth
		b.enabled.SetActive(bw.Enabled)
		b.down.SetText(strconv.Itoa(bw.GlobalDownKbps))
		b.up.SetText(strconv.Itoa(bw.GlobalUpKbps))
		b.quota.SetText(strconv.Itoa(bw.GlobalQuotaGiB))
		b.populating = false
	}
	feat := hp.svc.Bandwidth.Feature()
	lines := []string{hp.a.htr("tc: %s — %s", "tc: %s — %s", hp.stateLabel(feat), dashIfEmpty(feat.Detail))}
	lines = append(lines, hp.a.htr("Cuota global usada este mes: %.2f GiB", "Global quota used this month: %.2f GiB", hp.snap.QuotaUsedGiB))
	if hp.snap.QuotaExceeded {
		lines = append(lines, hp.a.htr("¡Cuota global superada! Se ha bloqueado el acceso a Internet hasta el siguiente mes o hasta desactivar la cuota.",
			"Global quota exceeded! Internet access has been blocked until next month or until the quota is disabled."))
	}
	b.status.SetText(strings.Join(lines, "\n"))

	// Known-device dropdown.
	var devVals, devLabels []string
	for _, d := range hp.snap.Devices {
		name := d.Name
		if d.Label != "" {
			name = d.Label + " · " + name
		}
		devVals = append(devVals, d.MAC)
		devLabels = append(devLabels, fmt.Sprintf("%s — %s", name, d.MAC))
	}
	if len(devVals) == 0 {
		devVals = []string{""}
		devLabels = []string{hp.a.htr("Sin dispositivos detectados", "No devices detected")}
	}
	cur := -1
	if b.devDrop.Selected() >= 0 && b.devDrop.Selected() < len(b.devVals) {
		mac, _ := hotspot.NormalizeMAC(b.limMAC.GetText())
		for i, v := range devVals {
			if v == mac {
				cur = i
				break
			}
		}
	}
	same := len(b.devVals) == len(devVals)
	if same {
		for i := range devVals {
			if b.devVals[i] != devVals[i] {
				same = false
				break
			}
		}
	}
	if !same {
		b.devVals = devVals
		b.devLabels = devLabels
		b.devDrop.SetItems(devLabels)
	}
	if cur >= 0 {
		b.devDrop.SetSelected(cur)
	}

	// Limits list key.
	var sig strings.Builder
	for _, v := range hp.view.limits {
		fmt.Fprintf(&sig, "%s|%s|%d|%d|%d|%d|%.1f|%.1f;", v.Limit.MAC, v.Limit.Profile, v.Limit.DownKbps,
			v.Limit.UpKbps, v.Limit.DailyMiB, v.Limit.MonthlyMiB, v.TodayMiB, v.MonthMiB)
	}
	if sig.String() == b.sig {
		return
	}
	b.sig = sig.String()
	for _, child := range b.list.Children() {
		b.list.Remove(child)
	}
	b.empty.SetText(hp.a.htr("No hay límites individuales configurados.", "No per-device limits configured."))
	if len(hp.view.limits) == 0 {
		b.empty.SetVisible(true)
		return
	}
	b.empty.SetVisible(false)
	for _, v := range hp.view.limits {
		v := v
		row := gtkui.NewBox(true, 4)
		row.AddCSSClass("card")
		top := gtkui.NewBox(false, 8)
		name := hp.deviceName(v.Limit.MAC)
		top.Append(newWrapLabel(fmt.Sprintf("%s (%s) · %s", name, v.Limit.MAC, hp.profileLabel(v.Limit.Profile)), "row-title"))
		down := hp.a.htr("Descarga", "Download")
		up := hp.a.htr("Subida", "Upload")
		info := fmt.Sprintf("%s %s · %s %s · %s %.1f MiB · %s %.1f MiB · %s %.1f / %.1f MiB",
			hp.a.htr("Baja", down), hotspot.FormatKbps(v.Limit.DownKbps), hp.a.htr("Sube", up), hotspot.FormatKbps(v.Limit.UpKbps),
			hp.a.htr("Hoy", "Today"), v.TodayMiB, hp.a.htr("Mes", "Month"), v.MonthMiB,
			hp.a.htr("Límite", "Limit"), float64(v.Limit.DailyMiB), float64(v.Limit.MonthlyMiB))
		row.Append(newWrapLabel(info, "dim"))
		del := hp.confirmButton(hp.a.htr("Eliminar límite", "Delete limit"), func() {
			hp.runCfg(hp.a.htr("Límite individual eliminado.", "Device limit removed."), func(ctx context.Context) error {
				cfg := hp.cfgCopy()
				return hp.svc.Bandwidth.DeleteLimit(ctx, &cfg, v.Limit.MAC)
			}, func() { b.dirty = false })
		})
		row.Append(del)
		row.Append(top)
		b.list.Append(row)
	}
	_ = time.Now
}

// deviceName looks up a display name for a MAC from the snapshot or labels.
func (hp *hostposPage) deviceName(mac string) string {
	for _, d := range hp.snap.Devices {
		if d.MAC == mac {
			if d.Label != "" {
				return d.Label
			}
			if d.Name != "" {
				return d.Name
			}
			if d.Vendor != "" {
				return d.Vendor
			}
		}
	}
	for _, w := range hp.view.whitelist {
		if w.MAC == mac {
			if w.Label != "" {
				return w.Label
			}
			if w.Name != "" {
				return w.Name
			}
		}
	}
	return hp.a.htr("Dispositivo", "Device")
}
