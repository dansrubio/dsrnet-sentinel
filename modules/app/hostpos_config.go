// modules/app/hostpos_config.go
// HostPOS WiFi configuration tab: basic WiFi, security, radio, signal and advanced connection policy.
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

// hpConfigUI holds the widgets of the WiFi settings tab.
type hpConfigUI struct {
	dirty       bool
	populating  bool
	optionSig   string
	adapterDrop *gtkui.DropDown
	adapterVals []string
	ssid        *gtkui.Entry
	pass        *gtkui.Entry
	showPass    *gtkui.CheckButton
	regen       *gtkui.Button
	hidden      *gtkui.CheckButton
	secDrop     *gtkui.DropDown
	secVals     []string
	secNote     *gtkui.Label
	bandDrop    *gtkui.DropDown
	bandVals    []string
	ch24        *gtkui.DropDown
	ch24Vals    []string
	ch5         *gtkui.DropDown
	ch5Vals     []string
	w24         *gtkui.DropDown
	w24Vals     []string
	w5          *gtkui.DropDown
	w5Vals      []string
	stdDrop     *gtkui.DropDown
	stdVals     []string
	txDrop      *gtkui.DropDown
	txVals      []string
	radioNote   *gtkui.Label
	radioInfo   *gtkui.Label
	wpsNote     *gtkui.Label
	valLabel    *gtkui.Label
	advMax      *gtkui.Entry
	advTime     *gtkui.Entry
	advIdle     *gtkui.Entry
	advIso      *gtkui.CheckButton
	advNet      *gtkui.CheckButton
	advLocal    *gtkui.CheckButton
	advUnauth   *gtkui.CheckButton
	sigSummary  *gtkui.Label
	sigList     *gtkui.Box
	sigEmpty    *gtkui.Label
	sigSig      string
}

// markDirty marks the form as edited unless it is being populated from the model.
func (hp *hostposPage) cfgChanged() {
	if !hp.cfg.populating {
		hp.cfg.dirty = true
	}
}

// addFieldRow appends an input labelled row to a card.
func (hp *hostposPage) addFieldRow(card *gtkui.Box, label string, w gtkui.Widgetter) {
	row := gtkui.NewBox(false, 10)
	lbl := newLabel(label, "input-label")
	lbl.SetSizeRequest(190, -1)
	row.Append(lbl)
	row.Append(w)
	card.Append(row)
}

// buildConfigTab creates every card of the WiFi settings tab.
func (hp *hostposPage) buildConfigTab() *gtkui.Box {
	page := sectionBox()
	adv := gtkui.NewFlowBox()

	// General and wireless security.
	gen := titledCard(hp.a.htr("Configuración general y seguridad inalámbrica", "General and wireless security"))
	hp.cfg.adapterDrop = gtkui.NewDropDown([]string{"—"})
	hp.cfg.adapterDrop.ConnectSelected(func() {
		hp.cfgChanged()
		hp.cfg.optionSig = ""
		hp.refreshRadioOptions(hp.snap.Caps, hp.readPartialSelection())
	})
	hp.addFieldRow(gen, hp.a.htr("Adaptador WiFi", "WiFi adapter"), hp.cfg.adapterDrop)
	hp.cfg.ssid = gtkui.NewEntry("")
	hp.cfg.ssid.SetPlaceholder(hp.a.htr("Nombre de la red (1–32 caracteres)", "Network name (1–32 characters)"))
	hp.cfg.ssid.ConnectChanged(hp.cfgChanged)
	hp.addFieldRow(gen, hp.a.htr("Nombre de red (SSID)", "Network name (SSID)"), hp.cfg.ssid)
	passRow := gtkui.NewBox(false, 8)
	hp.cfg.pass = gtkui.NewEntry("")
	hp.cfg.pass.SetPlaceholder(hp.a.htr("Contraseña WPA (8–63 caracteres)", "WPA passphrase (8–63 characters)"))
	hp.cfg.pass.SetVisibility(false)
	hp.cfg.pass.ConnectChanged(hp.cfgChanged)
	hp.cfg.showPass = gtkui.NewCheckButtonWithLabel(hp.a.htr("Mostrar", "Show"))
	hp.cfg.showPass.ConnectToggled(func() {
		hp.cfg.pass.SetVisibility(hp.cfg.showPass.GetActive())
	})
	hp.cfg.regen = gtkui.NewButtonWithLabel(hp.a.htr("Regenerar", "Regenerate"))
	hp.cfg.regen.SetTooltipText(hp.a.htr("Genera una contraseña aleatoria segura", "Generates a strong random passphrase"))
	hp.cfg.regen.ConnectClicked(func() {
		pass, err := hp.svc.Security.GeneratePassphrase()
		if err != nil {
			hp.setNotice(err.Error(), "bad")
			return
		}
		hp.cfg.pass.SetText(pass)
		hp.cfgChanged()
		hp.setNotice(hp.a.htr("Contraseña generada; pulsa Guardar cambios para conservarla.",
			"A new passphrase was generated; click Save changes to keep it."), "dim")
	})
	passRow.Append(hp.cfg.pass)
	passRow.Append(hp.cfg.showPass)
	passRow.Append(hp.cfg.regen)
	hp.addFieldRow(gen, hp.a.htr("Contraseña", "Passphrase"), passRow)
	hp.cfg.hidden = gtkui.NewCheckButtonWithLabel(hp.a.htr("Ocultar SSID", "Hide SSID"))
	hp.cfg.hidden.ConnectToggled(hp.cfgChanged)
	gen.Append(hp.cfg.hidden)
	hp.cfg.secDrop = gtkui.NewDropDown([]string{"—"})
	hp.cfg.secDrop.ConnectSelected(hp.cfgChanged)
	hp.addFieldRow(gen, hp.a.htr("Seguridad", "Security"), hp.cfg.secDrop)
	hp.cfg.secNote = newWrapLabel("", "dim")
	gen.Append(hp.cfg.secNote)
	hp.cfg.wpsNote = newWrapLabel("WPS: "+hp.a.htr("desactivado siempre (no se permite WPS por seguridad).",
		"always disabled (WPS is not allowed for security)."), "dim")
	gen.Append(hp.cfg.wpsNote)
	hp.cfg.valLabel = newWrapLabel("", "dim")
	gen.Append(hp.cfg.valLabel)
	adv.Append(gen)

	// Radio WiFi.
	radio := titledCard("Radio WiFi")
	hp.cfg.bandDrop = gtkui.NewDropDown([]string{"—"})
	hp.cfg.bandDrop.ConnectSelected(func() {
		hp.cfgChanged()
		hp.refreshRadioOptions(hp.snap.Caps, hp.readPartialSelection())
		hp.selectRadioWidgets(hp.readPartialSelection())
	})
	hp.addFieldRow(radio, hp.a.htr("Banda de frecuencia", "Frequency band"), hp.cfg.bandDrop)
	hp.cfg.ch24 = gtkui.NewDropDown([]string{"—"})
	hp.cfg.ch24.ConnectSelected(hp.cfgChanged)
	hp.addFieldRow(radio, hp.a.htr("Canal 2.4 GHz", "2.4 GHz channel"), hp.cfg.ch24)
	hp.cfg.ch5 = gtkui.NewDropDown([]string{"—"})
	hp.cfg.ch5.ConnectSelected(hp.cfgChanged)
	hp.addFieldRow(radio, hp.a.htr("Canal 5 GHz", "5 GHz channel"), hp.cfg.ch5)
	hp.cfg.w24 = gtkui.NewDropDown([]string{"—"})
	hp.cfg.w24.ConnectSelected(hp.cfgChanged)
	hp.addFieldRow(radio, hp.a.htr("Ancho de canal 2.4 GHz", "2.4 GHz channel width"), hp.cfg.w24)
	hp.cfg.w5 = gtkui.NewDropDown([]string{"—"})
	hp.cfg.w5.ConnectSelected(hp.cfgChanged)
	hp.addFieldRow(radio, hp.a.htr("Ancho de canal 5 GHz", "5 GHz channel width"), hp.cfg.w5)
	hp.cfg.stdDrop = gtkui.NewDropDown([]string{"—"})
	hp.cfg.stdDrop.ConnectSelected(hp.cfgChanged)
	hp.addFieldRow(radio, hp.a.htr("Estándar WiFi", "WiFi standard"), hp.cfg.stdDrop)
	hp.cfg.txDrop = gtkui.NewDropDown([]string{"—"})
	hp.cfg.txDrop.ConnectSelected(hp.cfgChanged)
	hp.addFieldRow(radio, hp.a.htr("Potencia de transmisión", "Transmit power"), hp.cfg.txDrop)
	hp.cfg.radioNote = newWrapLabel("", "dim")
	radio.Append(hp.cfg.radioNote)
	hp.cfg.radioInfo = newWrapLabel("", "dim")
	radio.Append(hp.cfg.radioInfo)
	adv.Append(radio)

	// Signal and radio monitoring.
	sig := titledCard(hp.a.htr("Señal y radio", "Signal and radio"))
	hp.cfg.sigSummary = newWrapLabel("", "dim")
	sig.Append(hp.cfg.sigSummary)
	hp.cfg.sigList = gtkui.NewBox(true, 6)
	sig.Append(hp.cfg.sigList)
	hp.cfg.sigEmpty = newWrapLabel("", "dim")
	sig.Append(hp.cfg.sigEmpty)
	adv.Append(sig)

	// Advanced connection policy.
	conn := titledCard(hp.a.htr("Control avanzado de conexiones", "Advanced connection control"))
	hp.cfg.advMax = gtkui.NewEntry("")
	hp.cfg.advMax.SetPlaceholder(strconv.Itoa(hotspot.DefaultConfig(nil).MaxClients))
	hp.cfg.advMax.ConnectChanged(hp.cfgChanged)
	hp.addFieldRow(conn, hp.a.htr("Máximo de dispositivos simultáneos", "Maximum simultaneous devices"), hp.cfg.advMax)
	hp.cfg.advTime = gtkui.NewEntry("")
	hp.cfg.advTime.SetPlaceholder(hp.a.htr("Minutos (0 = sin límite)", "Minutes (0 = unlimited)"))
	hp.cfg.advTime.ConnectChanged(hp.cfgChanged)
	hp.addFieldRow(conn, hp.a.htr("Tiempo máximo de conexión", "Maximum connection time"), hp.cfg.advTime)
	hp.cfg.advIdle = gtkui.NewEntry("")
	hp.cfg.advIdle.SetPlaceholder(hp.a.htr("Minutos (0 = desactivado)", "Minutes (0 = disabled)"))
	hp.cfg.advIdle.ConnectChanged(hp.cfgChanged)
	hp.addFieldRow(conn, hp.a.htr("Desconexión por inactividad", "Idle disconnect timeout"), hp.cfg.advIdle)
	hp.cfg.advIso = gtkui.NewCheckButtonWithLabel(hp.a.htr("Aislamiento entre clientes (Client Isolation)",
		"Client isolation"))
	hp.cfg.advIso.ConnectToggled(hp.cfgChanged)
	conn.Append(hp.cfg.advIso)
	hp.cfg.advNet = gtkui.NewCheckButtonWithLabel(hp.a.htr("Permitir acceso a Internet", "Allow Internet access"))
	hp.cfg.advNet.ConnectToggled(hp.cfgChanged)
	conn.Append(hp.cfg.advNet)
	hp.cfg.advLocal = gtkui.NewCheckButtonWithLabel(hp.a.htr("Permitir solamente acceso a la red local",
		"Allow local network access only"))
	hp.cfg.advLocal.ConnectToggled(hp.cfgChanged)
	conn.Append(hp.cfg.advLocal)
	hp.cfg.advUnauth = gtkui.NewCheckButtonWithLabel(hp.a.htr("Desconectar automáticamente dispositivos no autorizados",
		"Automatically disconnect unauthorized devices"))
	hp.cfg.advUnauth.ConnectToggled(hp.cfgChanged)
	conn.Append(hp.cfg.advUnauth)
	adv.Append(conn)

	page.Append(adv)
	actions := card()
	row := gtkui.NewBox(false, 8)
	save := gtkui.NewButtonWithLabel(hp.a.htr("Guardar cambios", "Save changes"))
	save.ConnectClicked(hp.saveConfigForm)
	apply := hp.confirmButton(hp.a.htr("Aplicar configuración al Hotspot", "Apply settings to hotspot"), func() {
		hp.applyConfigForm()
	})
	row.Append(save)
	row.Append(apply)
	actions.Append(row)
	actions.Append(newWrapLabel(hp.a.htr("Los cambios guardados se aplican al reiniciar el Hotspot. La aplicación valida hardware, seguridad y permisos antes de tocar el sistema.",
		"Saved settings take effect when the hotspot is applied. Hardware, security and permissions are validated before touching the system."), "dim"))
	page.Append(actions)
	return page
}

// readPartialSelection reads the values currently shown in the form.
func (hp *hostposPage) readPartialSelection() hotspot.Config {
	cfg := hp.cfgCopy()
	cfg.Adapter = hp.pickVal(hp.cfg.adapterVals, hp.cfg.adapterDrop, cfg.Adapter)
	cfg.SSID = hp.cfg.ssid.GetText()
	cfg.Passphrase = hp.cfg.pass.GetText()
	cfg.Hidden = hp.cfg.hidden.GetActive()
	cfg.Security = hp.pickVal(hp.cfg.secVals, hp.cfg.secDrop, cfg.Security)
	cfg.Band = hp.pickVal(hp.cfg.bandVals, hp.cfg.bandDrop, cfg.Band)
	cfg.Channel24, _ = strconv.Atoi(hp.pickVal(hp.cfg.ch24Vals, hp.cfg.ch24, strconv.Itoa(cfg.Channel24)))
	cfg.Channel5, _ = strconv.Atoi(hp.pickVal(hp.cfg.ch5Vals, hp.cfg.ch5, strconv.Itoa(cfg.Channel5)))
	cfg.Width24, _ = strconv.Atoi(hp.pickVal(hp.cfg.w24Vals, hp.cfg.w24, strconv.Itoa(cfg.Width24)))
	cfg.Width5, _ = strconv.Atoi(hp.pickVal(hp.cfg.w5Vals, hp.cfg.w5, strconv.Itoa(cfg.Width5)))
	cfg.Standard = hp.pickVal(hp.cfg.stdVals, hp.cfg.stdDrop, cfg.Standard)
	cfg.TxPower = hp.pickVal(hp.cfg.txVals, hp.cfg.txDrop, cfg.TxPower)
	return cfg
}

func (hp *hostposPage) pickVal(vals []string, d *gtkui.DropDown, fallback string) string {
	if d == nil || len(vals) == 0 {
		return fallback
	}
	i := d.Selected()
	if i < 0 || i >= len(vals) {
		return vals[0]
	}
	return vals[i]
}

func (hp *hostposPage) selectVal(vals []string, want string) int {
	for i, v := range vals {
		if v == want {
			return i
		}
	}
	return 0
}

func intStrings(vals []int) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = strconv.Itoa(v)
	}
	return out
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func labelsFor(vals []string, label func(string) string) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = label(v)
	}
	return out
}

func (hp *hostposPage) securityLabel(mode string) string {
	switch mode {
	case hotspot.SecWPA2:
		return hp.a.htr("WPA2-Personal", "WPA2-Personal")
	case hotspot.SecWPA3:
		return hp.a.htr("WPA3-Personal", "WPA3-Personal")
	case hotspot.SecMixed:
		return hp.a.htr("WPA2/WPA3 Mixto", "WPA2/WPA3 Mixed")
	case hotspot.SecOpen:
		return hp.a.htr("Abierta (insegura)", "Open (insecure)")
	}
	return mode
}

func (hp *hostposPage) bandLabelFor(band string) string {
	switch band {
	case hotspot.Band24:
		return "2.4 GHz"
	case hotspot.Band5:
		return "5 GHz"
	case hotspot.BandDual:
		return hp.a.htr("Dual Band (2.4 + 5 GHz)", "Dual Band (2.4 + 5 GHz)")
	case hotspot.BandAuto:
		return hp.a.htr("Automático", "Automatic")
	}
	return band
}

func (hp *hostposPage) widthLabel(v string) string {
	return v + " MHz"
}

func (hp *hostposPage) standardLabel(v string) string {
	switch v {
	case hotspot.StandardAuto:
		return hp.a.htr("Automático", "Automatic")
	case hotspot.StandardN:
		return "802.11n (WiFi 4)"
	case hotspot.StandardAC:
		return "802.11ac (WiFi 5)"
	case hotspot.StandardAX:
		return "802.11ax (WiFi 6)"
	}
	return v
}

func (hp *hostposPage) txLabel(v string) string {
	switch v {
	case hotspot.TxAuto:
		return hp.a.htr("Automática", "Automatic")
	case hotspot.TxLow:
		return hp.a.htr("Baja", "Low")
	case hotspot.TxMedium:
		return hp.a.htr("Media", "Medium")
	case hotspot.TxHigh:
		return hp.a.htr("Alta", "High")
	}
	return v
}

// refreshRadioOptions rebuilds security and radio dropdowns from detected capabilities.
func (hp *hostposPage) refreshRadioOptions(caps hotspot.Capabilities, desired hotspot.Config) {
	c := &hp.cfg
	if hp.svc == nil || len(caps.Adapters) == 0 {
		c.secVals = []string{hotspot.SecOpen}
		c.secDrop.SetItems(labelsFor(c.secVals, hp.securityLabel))
		c.bandVals = []string{hotspot.BandAuto}
		c.bandDrop.SetItems(labelsFor(c.bandVals, hp.bandLabelFor))
		c.ch24Vals, c.ch5Vals = []string{"0"}, []string{"0"}
		c.ch24.SetItems([]string{hp.a.htr("Automático", "Automatic")})
		c.ch5.SetItems([]string{hp.a.htr("Automático", "Automatic")})
		c.w24Vals, c.w5Vals = []string{"0"}, []string{"0"}
		c.w24.SetItems([]string{"—"})
		c.w5.SetItems([]string{"—"})
		c.stdVals = []string{hotspot.StandardAuto}
		c.stdDrop.SetItems([]string{hp.standardLabel(hotspot.StandardAuto)})
		c.txVals = []string{hotspot.TxAuto}
		c.txDrop.SetItems([]string{hp.txLabel(hotspot.TxAuto)})
		c.txDrop.SetSensitive(false)
		c.radioNote.SetText(hp.a.htr("No hay adaptadores WiFi detectados; las opciones de radio quedan deshabilitadas.",
			"No WiFi adapters detected; radio options are disabled."))
		c.secNote.SetText("")
		return
	}
	adapter, ok := caps.AdapterByName(desired.Adapter)
	if !ok {
		adapter, _ = caps.Selected()
	}
	// Security modes: hide only modes the hardware rejects; show pending reasons.
	var secVals, secLabels, secNotes []string
	openFeat := hotspot.Feature{State: hotspot.StateAvailable}
	if f, ok := adapter.Features[hotspot.FeatOpen]; ok {
		openFeat = f
	}
	for _, pair := range []struct {
		mode string
		key  string
	}{
		{hotspot.SecWPA2, hotspot.FeatWPA2},
		{hotspot.SecWPA3, hotspot.FeatWPA3},
		{hotspot.SecMixed, hotspot.FeatMixed},
	} {
		f := hotspot.AdapterFeature(caps, adapter, pair.key)
		if f.State == "" || f.State == hotspot.StateUnsupported {
			if pair.mode == hotspot.SecWPA2 && adapter.SupportsAP {
				f = hotspot.Feature{State: hotspot.StateAvailable}
			} else {
				secNotes = append(secNotes, hp.securityLabel(pair.mode)+": "+hp.stateLabel(f)+" — "+f.Detail)
				continue
			}
		}
		secVals = append(secVals, pair.mode)
		secLabels = append(secLabels, hp.securityLabel(pair.mode))
		if !f.Available() {
			secNotes = append(secNotes, hp.securityLabel(pair.mode)+": "+hp.stateLabel(f)+" — "+f.Detail)
		}
	}
	if openFeat.Available() {
		secVals = append(secVals, hotspot.SecOpen)
		secLabels = append(secLabels, hp.securityLabel(hotspot.SecOpen))
	}
	if !containsString(secVals, desired.Security) {
		secVals = append(secVals, desired.Security)
		secLabels = append(secLabels, hp.securityLabel(desired.Security)+" ("+hp.a.htr("no disponible", "unavailable")+")")
	}
	c.secVals = secVals
	c.secDrop.SetItems(secLabels)
	c.secDrop.SetSelected(hp.selectVal(secVals, desired.Security))
	c.secNote.SetText(strings.Join(secNotes, "\n"))

	// Bands.
	bandOpts := hp.svc.Radio.Bands(caps, adapter.Name)
	var bandVals, bandLabels, notes []string
	for _, bo := range bandOpts {
		label := hp.bandLabelFor(bo.Band)
		if bo.Feature.Available() {
			bandVals = append(bandVals, bo.Band)
			bandLabels = append(bandLabels, label)
		} else {
			notes = append(notes, label+": "+hp.stateLabel(bo.Feature)+" — "+bo.Feature.Detail)
		}
	}
	if !containsString(bandVals, desired.Band) && len(bandVals) > 0 {
		desired.Band = bandVals[0]
	}
	if len(bandVals) == 0 {
		bandVals = []string{hotspot.BandAuto}
		bandLabels = []string{hp.bandLabelFor(hotspot.BandAuto) + " (" + hp.a.htr("no disponible", "unavailable") + ")"}
	}
	c.bandVals = bandVals
	c.bandDrop.SetItems(bandLabels)
	c.bandDrop.SetSelected(hp.selectVal(bandVals, desired.Band))

	// Channels, widths and standards depend on the selected band.
	use24 := desired.Band == hotspot.Band24 || desired.Band == hotspot.BandAuto || desired.Band == hotspot.BandDual
	use5 := desired.Band == hotspot.Band5 || desired.Band == hotspot.BandAuto || desired.Band == hotspot.BandDual
	b24, has24 := adapter.BandCapability(hotspot.Band24)
	b5, has5 := adapter.BandCapability(hotspot.Band5)
	f24 := hotspot.AdapterFeature(caps, adapter, hotspot.FeatBand24)
	f5 := hotspot.AdapterFeature(caps, adapter, hotspot.FeatBand5)

	fillBand := func(bandKey string, bc hotspot.BandCapability, exists, use bool, feat hotspot.Feature, curCh, curW int,
		chDrop *gtkui.DropDown, chVals *[]string, wDrop *gtkui.DropDown, wVals *[]string) {
		var chV, wV []string
		var chL, wL []string
		chV = append(chV, "0")
		chL = append(chL, hp.a.htr("Automático (ACS)", "Automatic (ACS)"))
		if use && exists && feat.Available() {
			for _, ch := range bc.Channels {
				if ch.Disabled || ch.NoIR || ch.Number <= 0 {
					continue
				}
				chV = append(chV, strconv.Itoa(ch.Number))
				chL = append(chL, hotspot.ChannelLabel(ch))
			}
			for _, w := range bc.WidthsMHz {
				wV = append(wV, strconv.Itoa(w))
				wL = append(wL, fmt.Sprintf("%d MHz", w))
			}
		}
		if len(wV) == 0 {
			wV = []string{"0"}
			wL = []string{"—"}
		}
		*chVals, *wVals = chV, wV
		chDrop.SetItems(chL)
		wDrop.SetItems(wL)
		chDrop.SetSensitive(use && exists && feat.Available())
		wDrop.SetSensitive(use && exists && feat.Available())
		if use {
			curCh = chooseInt(chV, curCh)
			curW = chooseInt(wV, curW)
		}
		chDrop.SetSelected(hp.selectVal(chV, strconv.Itoa(curCh)))
		wDrop.SetSelected(hp.selectVal(wV, strconv.Itoa(curW)))
		_ = bandKey
	}
	// Reset desired channels/widths when the current band is not allowed.
	fillBand(hotspot.Band24, b24, has24, use24, f24, desired.Channel24, desired.Width24,
		c.ch24, &c.ch24Vals, c.w24, &c.w24Vals)
	fillBand(hotspot.Band5, b5, has5, use5, f5, desired.Channel5, desired.Width5,
		c.ch5, &c.ch5Vals, c.w5, &c.w5Vals)

	// Standards supported by the active bands.
	var stdVals []string
	stdVals = append(stdVals, hotspot.StandardAuto)
	var supported []string
	if use24 && has24 {
		supported = append(supported, b24.Standards...)
	} else if use5 && has5 {
		supported = append(supported, b5.Standards...)
	} else if len(adapter.Bands) > 0 {
		supported = append(supported, adapter.Bands[0].Standards...)
	}
	if use24 && use5 && has24 && has5 {
		common := map[string]bool{}
		for _, s := range b24.Standards {
			common[s] = true
		}
		var inter []string
		for _, s := range b5.Standards {
			if common[s] {
				inter = append(inter, s)
			}
		}
		supported = inter
	}
	for _, pref := range []string{hotspot.StandardN, hotspot.StandardAC, hotspot.StandardAX} {
		if containsString(supported, pref) {
			stdVals = append(stdVals, pref)
		}
	}
	c.stdVals = stdVals
	c.stdDrop.SetItems(labelsFor(stdVals, hp.standardLabel))
	c.stdDrop.SetSelected(hp.selectVal(stdVals, desired.Standard))

	// Transmit power is only offered when the driver exposes it.
	txFeat := hp.svc.Radio.TxPowerFeature(caps, adapter.Name)
	if txFeat.Available() {
		c.txVals = []string{hotspot.TxAuto, hotspot.TxLow, hotspot.TxMedium, hotspot.TxHigh}
		c.txDrop.SetItems(labelsFor(c.txVals, hp.txLabel))
		c.txDrop.SetSensitive(true)
		c.txDrop.SetSelected(hp.selectVal(c.txVals, desired.TxPower))
	} else {
		c.txVals = []string{hotspot.TxAuto}
		c.txDrop.SetItems([]string{hp.txLabel(hotspot.TxAuto) + " (" + hp.stateLabel(txFeat) + ")"})
		c.txDrop.SetSensitive(false)
		notes = append(notes, hp.a.htr("Potencia de transmisión", "Transmit power")+": "+hp.stateLabel(txFeat)+" — "+txFeat.Detail)
	}
	c.radioNote.SetText(strings.Join(notes, "\n"))
	c.radioInfo.SetText(hp.adapterInfoText(adapter))
}

func chooseInt(vals []string, want int) int {
	for _, v := range vals {
		if v == strconv.Itoa(want) {
			return want
		}
	}
	if len(vals) > 0 {
		if n, err := strconv.Atoi(vals[0]); err == nil {
			return n
		}
	}
	return 0
}

func (hp *hostposPage) adapterInfoText(a hotspot.Adapter) string {
	var sb strings.Builder
	sb.WriteString(hp.a.htr("Adaptador: %s · Interfaz: %s · Estado: %s\n", "Adapter: %s · Interface: %s · State: %s", a.Name, a.Model, a.State))
	if a.Vendor != "" || a.Model != "" {
		sb.WriteString(hp.a.htr("Fabricante/modelo: %s %s · Chipset: %s\n", "Vendor/model: %s %s · Chipset: %s", a.Vendor, a.Model, dashIfEmpty(a.Chipset)))
	}
	if a.Driver != "" {
		sb.WriteString(hp.a.htr("Controlador: %s %s\n", "Driver: %s %s", a.Driver, a.DriverVersion))
	}
	for _, b := range a.Bands {
		usable := 0
		for _, ch := range b.Channels {
			if !ch.Disabled && !ch.NoIR {
				usable++
			}
		}
		sb.WriteString(hp.a.htr("Banda %s GHz: %d canales utilizables de %d · Anchos: %v · Estándares: %v\n",
			"Band %s GHz: %d usable channels of %d · Widths: %v · Standards: %v",
			b.Band, usable, len(b.Channels), b.WidthsMHz, b.Standards))
	}
	sb.WriteString(hp.a.htr("Modos: %v · AP: %s · Dual Band simultáneo: %s\n", "Modes: %v · AP: %s · Simultaneous dual band: %s",
		a.SupportedModes, yesNo(a.SupportsAP, hp), yesNo(a.SupportsDualBand, hp)))
	sb.WriteString(hp.a.htr("Interfaces AP simultáneas: %d · Potencia configurable: %s",
		"Simultaneous AP interfaces: %d · Configurable power: %s", a.MaxAPInterfaces, yesNo(a.TxPowerConfigurable, hp)))
	return sb.String()
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func yesNo(v bool, hp *hostposPage) string {
	if v {
		return hp.a.htr("Sí", "Yes")
	}
	return hp.a.htr("No", "No")
}

// selectRadioWidgets picks saved values in the freshly rebuilt radio dropdowns.
func (hp *hostposPage) selectRadioWidgets(cfg hotspot.Config) {
	c := &hp.cfg
	old := c.populating
	c.populating = true
	defer func() { c.populating = old }()
	c.ch24.SetSelected(hp.selectVal(c.ch24Vals, strconv.Itoa(cfg.Channel24)))
	c.ch5.SetSelected(hp.selectVal(c.ch5Vals, strconv.Itoa(cfg.Channel5)))
	c.w24.SetSelected(hp.selectVal(c.w24Vals, strconv.Itoa(cfg.Width24)))
	c.w5.SetSelected(hp.selectVal(c.w5Vals, strconv.Itoa(cfg.Width5)))
	c.stdDrop.SetSelected(hp.selectVal(c.stdVals, cfg.Standard))
	if len(c.txVals) > 0 {
		c.txDrop.SetSelected(hp.selectVal(c.txVals, cfg.TxPower))
	}
}

// populateConfig fills the configuration widgets from a persisted config.
func (hp *hostposPage) populateConfig(cfg hotspot.Config, caps hotspot.Capabilities) {
	c := &hp.cfg
	c.populating = true
	defer func() { c.populating = false }()
	// Adapter list.
	adapterVals := make([]string, len(caps.Adapters))
	adapterLabels := make([]string, len(caps.Adapters))
	for i, a := range caps.Adapters {
		adapterVals[i] = a.Name
		label := a.Name
		if a.Model != "" {
			label += " · " + a.Model
		}
		if !a.SupportsAP {
			label += " (" + hp.a.htr("sin AP", "no AP") + ")"
		}
		adapterLabels[i] = label
	}
	if len(adapterVals) == 0 {
		adapterVals = []string{cfg.Adapter}
		adapterLabels = []string{hp.a.htr("Sin adaptadores WiFi", "No WiFi adapters")}
	}
	// Avoid resetting the dropdown while the user is editing.
	if c.optionSig == "" || len(c.adapterVals) != len(adapterVals) {
		c.adapterVals = adapterVals
		c.adapterDrop.SetItems(adapterLabels)
	}
	c.adapterDrop.SetSelected(hp.selectVal(c.adapterVals, cfg.Adapter))
	c.ssid.SetText(cfg.SSID)
	c.pass.SetText(cfg.Passphrase)
	c.hidden.SetActive(cfg.Hidden)
	c.advMax.SetText(strconv.Itoa(cfg.MaxClients))
	c.advTime.SetText(strconv.Itoa(cfg.MaxConnectionMinutes))
	c.advIdle.SetText(strconv.Itoa(cfg.IdleTimeoutMinutes))
	c.advIso.SetActive(cfg.ClientIsolation)
	c.advNet.SetActive(cfg.AllowInternet)
	c.advLocal.SetActive(cfg.LocalOnly)
	c.advUnauth.SetActive(cfg.AutoDisconnectUnauth)
	c.secDrop.SetSelected(hp.selectVal(c.secVals, cfg.Security))
	c.bandDrop.SetSelected(hp.selectVal(c.bandVals, cfg.Band))
	hp.selectRadioWidgets(cfg)
}

// saveConfigForm reads, validates and persists the configuration without applying it.
func (hp *hostposPage) saveConfigForm() {
	cfg, err := hp.readConfigForm()
	if err != nil {
		hp.setNotice(err.Error(), "bad")
		return
	}
	hp.runCfg(hp.a.htr("Configuración guardada. Aplícala para reiniciar el Hotspot con los nuevos valores.",
		"Settings saved. Apply them to restart the hotspot with the new values."), func(ctx context.Context) error {
		res, err := hp.svc.Hotspot.Save(ctx, cfg)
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
	}, func() { hp.cfg.dirty = false })
}

// applyConfigForm saves, validates and applies the configuration to the system.
func (hp *hostposPage) applyConfigForm() {
	cfg, err := hp.readConfigForm()
	if err != nil {
		hp.setNotice(err.Error(), "bad")
		return
	}
	hp.runCfg(hp.a.htr("Configuración aplicada y Hotspot verificado correctamente.",
		"Settings applied and hotspot verified successfully."), func(ctx context.Context) error {
		res, err := hp.svc.Hotspot.Apply(ctx, cfg)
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
	}, func() { hp.cfg.dirty = false })
}

// readConfigForm validates and combines all widget values into a Config.
func (hp *hostposPage) readConfigForm() (hotspot.Config, error) {
	cfg := hp.cfgCopy()
	c := &hp.cfg
	cfg.Adapter = hp.pickVal(c.adapterVals, c.adapterDrop, cfg.Adapter)
	cfg.SSID = strings.TrimSpace(c.ssid.GetText())
	cfg.Passphrase = c.pass.GetText()
	cfg.Hidden = c.hidden.GetActive()
	cfg.Security = hp.pickVal(c.secVals, c.secDrop, cfg.Security)
	cfg.Band = hp.pickVal(c.bandVals, c.bandDrop, cfg.Band)
	var err error
	if cfg.Channel24, err = strconv.Atoi(hp.pickVal(c.ch24Vals, c.ch24, "0")); err != nil {
		return cfg, fmt.Errorf("%s: %w", hp.a.htr("Canal 2.4 GHz inválido", "Invalid 2.4 GHz channel"), hotspot.ErrInvalid)
	}
	if cfg.Channel5, err = strconv.Atoi(hp.pickVal(c.ch5Vals, c.ch5, "0")); err != nil {
		return cfg, fmt.Errorf("%s: %w", hp.a.htr("Canal 5 GHz inválido", "Invalid 5 GHz channel"), hotspot.ErrInvalid)
	}
	if cfg.Width24, err = strconv.Atoi(hp.pickVal(c.w24Vals, c.w24, "0")); err != nil {
		return cfg, fmt.Errorf("%s: %w", hp.a.htr("Ancho de canal 2.4 GHz inválido", "Invalid 2.4 GHz width"), hotspot.ErrInvalid)
	}
	if cfg.Width5, err = strconv.Atoi(hp.pickVal(c.w5Vals, c.w5, "0")); err != nil {
		return cfg, fmt.Errorf("%s: %w", hp.a.htr("Ancho de canal 5 GHz inválido", "Invalid 5 GHz width"), hotspot.ErrInvalid)
	}
	cfg.Standard = hp.pickVal(c.stdVals, c.stdDrop, cfg.Standard)
	cfg.TxPower = hp.pickVal(c.txVals, c.txDrop, cfg.TxPower)
	cfg.WPSOff = true
	// Keep password and SSID even when the security dropdown is "open" so the warning is visible.
	if cfg.Security == hotspot.SecOpen {
		cfg.Passphrase = ""
	}
	if cfg.MaxClients, err = atoiField(hp.a.htr("máximo de dispositivos", "maximum devices"), c.advMax.GetText()); err != nil {
		return cfg, err
	}
	if cfg.MaxConnectionMinutes, err = atoiField(hp.a.htr("tiempo máximo de conexión", "maximum connection time"), c.advTime.GetText()); err != nil {
		return cfg, err
	}
	if cfg.IdleTimeoutMinutes, err = atoiField(hp.a.htr("desconexión por inactividad", "idle timeout"), c.advIdle.GetText()); err != nil {
		return cfg, err
	}
	cfg.ClientIsolation = c.advIso.GetActive()
	cfg.AllowInternet = c.advNet.GetActive()
	cfg.LocalOnly = c.advLocal.GetActive()
	cfg.AutoDisconnectUnauth = c.advUnauth.GetActive()
	return cfg, nil
}

func atoiField(label, raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", label, hotspot.ErrInvalid)
	}
	return n, nil
}

// runCfg runs an action and calls done on success before refreshing.
func (hp *hostposPage) runCfg(okMsg string, fn func(ctx context.Context) error, done func()) {
	if hp.svc == nil {
		hp.setNotice(hp.a.htr("El servicio aún no está disponible.", "The service is not ready yet."), "bad")
		return
	}
	hp.setNotice(hp.a.htr("Procesando…", "Working…"), "dim")
	go func() {
		ctx, cancel := context.WithTimeout(hp.ctx, 20*time.Second)
		defer cancel()
		err := fn(ctx)
		gtkui.IdleAdd(func() {
			if hp.stopped.Load() || hp.a.hp != hp {
				return
			}
			if err != nil {
				hp.setNotice(hp.a.htr("No se pudo completar la operación: %v", "The operation could not be completed: %v", err), "bad")
			} else {
				hp.setNotice(okMsg, "ok")
				if done != nil {
					done()
				}
			}
			hp.listsDirty = true
			hp.reloadSoon()
		})
	}()
}

// applyConfig updates dynamic option lists, notices and live radio information.
func (hp *hostposPage) applyConfig() {
	cfg := hp.snap.Config
	caps := hp.snap.Caps
	c := &hp.cfg
	if c.ssid == nil {
		return
	}
	// Populate from the model only when the form is clean.
	if !c.dirty {
		hp.populateConfig(cfg, caps)
	}
	// Recompute radio options when capabilities, adapter or band changed in the model.
	sig := fmt.Sprintf("%s|%s|%d", caps.DetectedAt, cfg.Adapter, len(caps.Adapters))
	bandChanged := c.optionSig != "" && !c.dirty && !strings.HasPrefix(c.optionSig, sig)
	if c.optionSig == "" || (!c.dirty && (sig != c.optionSig || bandChanged)) {
		desired := cfg
		if c.dirty {
			desired = hp.readPartialSelection()
		}
		c.populating = true
		hp.refreshRadioOptions(caps, desired)
		c.populating = false
		c.optionSig = sig
		if !c.dirty {
			c.secDrop.SetSelected(hp.selectVal(c.secVals, cfg.Security))
			c.bandDrop.SetSelected(hp.selectVal(c.bandVals, cfg.Band))
			hp.selectRadioWidgets(cfg)
		} else {
			c.secDrop.SetSelected(hp.selectVal(c.secVals, desired.Security))
		}
	} else if c.dirty && c.optionSig != "" && c.bandDrop != nil {
		// Keep radio options in sync with the selected band while editing.
		desired := hp.readPartialSelection()
		hp.cfg.populating = true
		hp.refreshRadioOptions(caps, desired)
		hp.selectRadioWidgets(desired)
		hp.cfg.populating = false
	}
	// Validation preview.
	v := hp.snap.Validation
	var lines []string
	for _, e := range v.Errors {
		lines = append(lines, "✗ "+e)
	}
	for _, w := range v.Warnings {
		lines = append(lines, "⚠ "+w)
	}
	if len(lines) == 0 {
		lines = []string{hp.a.htr("✓ La configuración guardada es válida para el hardware detectado.", "✓ Saved configuration is valid for the detected hardware.")}
	}
	c.valLabel.SetText(strings.Join(lines, "\n"))
	hp.updateSignalSection()
}

// updateSignalSection renders live radio state and per-client signal bars.
func (hp *hostposPage) updateSignalSection() {
	c := &hp.cfg
	st := hp.snap.Status
	adapter, _ := hp.selectedAdapter()
	var head strings.Builder
	if st.Running {
		head.WriteString(hp.a.htr("Hotspot activo en %s · Banda %s · Canal %d · Ancho %d MHz · %d MHz",
			"Hotspot running on %s · Band %s · Channel %d · Width %d MHz · %d MHz",
			st.Adapter, dashIfEmpty(st.Band), st.Channel, st.ChannelWidth, st.FrequencyMHz))
	} else {
		head.WriteString(hp.a.htr("Hotspot desactivado. Adaptador %s · Estado de interfaz: %s",
			"Hotspot stopped. Adapter %s · Interface state: %s", adapter.Name, dashIfEmpty(st.Mode)))
	}
	if st.LastError != "" {
		head.WriteString("\n" + hp.a.htr("Último error: ", "Last error: ") + st.LastError)
	}
	if hp.snap.LastError != "" {
		head.WriteString("\n" + hp.snap.LastError)
	}
	c.sigSummary.SetText(head.String())
	var sig strings.Builder
	var devices []hotspot.Device
	for _, d := range hp.snap.Devices {
		if d.Connected && d.HasSignal {
			devices = append(devices, d)
			fmt.Fprintf(&sig, "%s|%d|%d|%s;", d.MAC, d.SignalDBM, d.SignalQuality, d.Label)
		}
	}
	if sig.String() == c.sigSig {
		return
	}
	c.sigSig = sig.String()
	for _, child := range c.sigList.Children() {
		c.sigList.Remove(child)
	}
	if len(devices) == 0 {
		c.sigEmpty.SetText(hp.a.htr("No hay mediciones RSSI disponibles. Requiere hotspot activo con clientes y soporte del controlador (iw/hostapd).",
			"No RSSI measurements available. Requires a running hotspot with clients and driver support (iw/hostapd)."))
		c.sigEmpty.SetVisible(true)
		return
	}
	c.sigEmpty.SetVisible(false)
	for _, d := range devices {
		row := gtkui.NewBox(false, 10)
		name := d.Name
		if d.Label != "" {
			name = d.Label + " · " + d.Name
		}
		lbl := newLabel(fmt.Sprintf("%s (%s) · %d dBm · %d%%", trimPreview(name, 38), d.MAC, d.SignalDBM, d.SignalQuality), "row-title")
		lbl.SetSizeRequest(300, -1)
		bar := gtkui.NewProgressBar()
		bar.SetShowText(false)
		bar.SetFraction(float64(d.SignalQuality) / 100.0)
		bar.SetHExpand(true)
		row.Append(lbl)
		row.Append(bar)
		c.sigList.Append(row)
	}
}
