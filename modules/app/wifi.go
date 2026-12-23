// modules/app/wifi.go
// Wi-Fi analyzer page: current wireless links, background network scanning and nearby network rows.
// Used by window.go; depends on sections.go helpers, text.go, gtkui,
// modules/dashboard, modules/domain and modules/platform.

package main

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

const (
	wifiScanJobTimeout = 40 * time.Second
	maxWifiRows        = 100
)

type wifiIfaceRowW struct {
	root                 *gtkui.Box
	title, state, detail *gtkui.Label
}

type wifiNetRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	copyBtn       *gtkui.Button
	copyTitle     string
	copyText      string
}

func newWifiIfaceRow() wifiIfaceRowW {
	root := card()
	head := gtkui.NewBox(false, 8)
	title := newLabel("", "row-title")
	title.SetHExpand(true)
	state := newLabel("", "badge")
	head.Append(title)
	head.Append(state)
	detail := newWrapLabel("", "dim")
	root.Append(head)
	root.Append(detail)
	return wifiIfaceRowW{root: root, title: title, state: state, detail: detail}
}

func (a *app) newWifiNetRow(idx int) wifiNetRowW {
	root := card()
	row := wifiNetRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	head := gtkui.NewBox(false, 8)
	row.title.SetHExpand(true)
	head.Append(row.title)
	row.copyBtn = a.newCopyChip(
		func() string { return a.wifiScanRows[idx].copyTitle },
		func() string { return a.wifiScanRows[idx].copyText },
	)
	head.Append(row.copyBtn)
	root.Append(head)
	root.Append(row.detail)
	return row
}

// buildWifi creates the Wi-Fi analyzer page with current links and a scan card.
func (a *app) buildWifi() *gtkui.Box {
	box := a.page("wifi")
	box.Append(newWrapLabel(a.tr("wifi.intro"), "dim"))

	box.Append(newLabel(a.tr("wifi.interfaces"), "section-title"))
	a.wifiBox = gtkui.NewBox(true, 10)
	box.Append(a.wifiBox)
	a.wifiEmpty = newWrapLabel(a.tr("wifi.empty"), "dim")
	box.Append(a.wifiEmpty)

	scan := titledCard(a.tr("wifi.scanTitle"))
	scan.Append(newWrapLabel(a.tr("wifi.scanHint"), "dim"))
	row := gtkui.NewBox(false, 10)
	a.wifiScanBtn = gtkui.NewButtonWithLabel(a.tr("wifi.scan"))
	a.wifiScanBtn.ConnectClicked(func() { a.runWifiScan() })
	row.Append(a.wifiScanBtn)
	a.wifiScanStatus = newWrapLabel("", "dim")
	a.wifiScanStatus.SetHExpand(true)
	a.wifiScanStatus.SetVisible(false)
	row.Append(a.wifiScanStatus)
	scan.Append(row)
	entry := a.searchEntry(a.wifiQuery, func(q string) {
		a.wifiQuery = q
		a.renderWifiNetworks()
	})
	scan.Append(searchToolbar(entry))
	a.wifiScanSummary = newLabel("", "card-title")
	a.wifiScanSummary.SetVisible(false)
	scan.Append(a.wifiScanSummary)
	a.wifiScanBox = gtkui.NewBox(true, 8)
	scan.Append(a.wifiScanBox)
	a.wifiScanEmpty = newWrapLabel(a.tr("wifi.scanEmptyHint"), "dim")
	scan.Append(a.wifiScanEmpty)
	box.Append(scan)
	return box
}

// stopWifiScan cancels a running scan and advances the scan sequence so any
// already queued callback becomes a no-op.
func (a *app) stopWifiScan() {
	if a.wifiScanCancel != nil {
		a.wifiScanCancel()
		a.wifiScanCancel = nil
	}
	a.wifiScanSeq++
	a.wifiScanning = false
}

// wifiScanCurrent reports whether a scan result belongs to the active scan
// and its widgets are still the ones that started it.
func (a *app) wifiScanCurrent(seq int, btn *gtkui.Button) bool {
	return !a.closed && a.wifiScanning && a.wifiScanSeq == seq && a.wifiScanBtn == btn
}

func (a *app) setWifiScanEnabled(enabled bool) {
	if a.wifiScanBtn != nil {
		a.wifiScanBtn.SetSensitive(enabled && !a.wifiScanning)
	}
}

func (a *app) setWifiScanHint(text string, bad bool) {
	a.wifiScanHint = text
	a.wifiScanHintBad = bad
	a.renderWifiNetworks()
}

func (a *app) showWifiError(text string, bad bool) {
	if a.wifiEmpty == nil {
		return
	}
	for _, row := range a.wifiIfaceRows {
		row.root.SetVisible(false)
	}
	a.wifiEmpty.SetText(text)
	a.wifiEmpty.SetVisible(true)
	a.wifiIfaceNames = nil
	a.wifiConnected = nil
	a.wifiNetworks = nil
	a.setWifiScanHint(text, bad)
}

// updateWifi renders the wireless interfaces collected off the GTK thread
// and re-renders scan results.
func (a *app) updateWifi(snap dashboard.Snapshot, live liveSnapshot) {
	if a.wifiBox == nil || a.wifiEmpty == nil {
		return
	}
	if live.wifiOff {
		a.setWifiScanEnabled(false)
		a.showWifiError(a.tr("wifi.unsupported"), false)
		return
	}
	ifaces, err := live.wifi, live.wifiErr
	if err != nil {
		a.setWifiScanEnabled(false)
		if errors.Is(err, platform.ErrNotSupported) {
			a.showWifiError(a.tr("wifi.unsupported"), false)
		} else {
			a.showWifiError(a.tr("wifi.interfacesError", err.Error()), true)
		}
		return
	}
	rates := make(map[string]dashboard.IfaceRow, len(snap.Interfaces))
	for _, f := range snap.Interfaces {
		rates[f.Iface] = f
	}
	l := a.prefs.Language
	a.wifiConnected = make(map[string]struct{}, len(ifaces))
	names := make([]string, 0, len(ifaces))
	for i, w := range ifaces {
		for i >= len(a.wifiIfaceRows) {
			row := newWifiIfaceRow()
			a.wifiIfaceRows = append(a.wifiIfaceRows, row)
			a.wifiBox.Append(row.root)
		}
		row := a.wifiIfaceRows[i]
		row.root.SetVisible(true)
		row.title.SetText(w.Name)
		row.state.SetText(l.wifiIfaceState(w))
		setStateClass(row.state, w.Connected)
		var rx, tx string
		if f, ok := rates[w.Name]; ok {
			rx, tx = dashboard.FormatRate(f.RxRate), dashboard.FormatRate(f.TxRate)
		}
		row.detail.SetText(l.wifiIfaceDetail(w, rx, tx))
		names = append(names, w.Name)
		if w.Connected && w.BSSID != "" {
			a.wifiConnected[strings.ToLower(w.BSSID)] = struct{}{}
		}
	}
	for _, row := range a.wifiIfaceRows[len(ifaces):] {
		row.root.SetVisible(false)
	}
	a.wifiIfaceNames = names
	if len(ifaces) == 0 {
		a.wifiEmpty.SetText(a.tr("wifi.empty"))
		a.wifiEmpty.SetVisible(true)
		a.wifiNetworks = nil
		a.wifiScanHint = a.tr("wifi.noHardware")
		a.wifiScanHintBad = false
		a.setWifiScanEnabled(false)
	} else {
		a.wifiEmpty.SetVisible(false)
		a.setWifiScanEnabled(true)
	}
	a.renderWifiNetworks()
}

// renderWifiNetworks updates the nearby network rows from a.wifiNetworks,
// applying the search query before the row cap.
func (a *app) renderWifiNetworks() {
	if a.wifiScanBox == nil || a.wifiScanEmpty == nil || a.wifiScanSummary == nil {
		return
	}
	l := a.prefs.Language
	type wifiText struct {
		title, detail string
	}
	all := make([]wifiText, 0, len(a.wifiNetworks))
	filtered := make([]wifiText, 0, len(a.wifiNetworks))
	for _, n := range a.wifiNetworks {
		_, connected := a.wifiConnected[strings.ToLower(n.BSSID)]
		t := wifiText{title: l.wifiNetworkTitle(n, connected), detail: l.wifiNetworkDetail(n)}
		all = append(all, t)
		if matchesQuery(a.wifiQuery, t.title, t.detail, n.SSID, n.BSSID, n.Security) {
			filtered = append(filtered, t)
		}
	}
	if len(all) == 0 {
		for _, row := range a.wifiScanRows {
			row.root.SetVisible(false)
		}
		a.wifiScanSummary.SetVisible(false)
		hint := a.wifiScanHint
		if hint == "" {
			hint = a.tr("wifi.scanEmptyHint")
		}
		a.wifiScanEmpty.SetText(hint)
		a.wifiScanEmpty.RemoveCSSClass("dim")
		a.wifiScanEmpty.RemoveCSSClass("bad")
		if a.wifiScanHintBad {
			a.wifiScanEmpty.AddCSSClass("bad")
		} else {
			a.wifiScanEmpty.AddCSSClass("dim")
		}
		a.wifiScanEmpty.SetVisible(!a.wifiScanning)
		return
	}
	shown := len(filtered)
	if shown > maxWifiRows {
		shown = maxWifiRows
	}
	summary := l.t("wifi.scanSummary", len(all))
	if strings.TrimSpace(a.wifiQuery) != "" {
		summary = a.filteredSummary(summary, len(filtered), len(all))
	}
	if shown < len(filtered) {
		summary = joinNonEmpty(" · ", summary, l.t("wifi.truncated", maxWifiRows))
	}
	a.wifiScanSummary.SetText(summary)
	a.wifiScanSummary.SetVisible(true)
	for i := 0; i < shown; i++ {
		for i >= len(a.wifiScanRows) {
			a.wifiScanRows = append(a.wifiScanRows, a.newWifiNetRow(i))
			a.wifiScanBox.Append(a.wifiScanRows[i].root)
		}
		row := &a.wifiScanRows[i]
		row.root.SetVisible(true)
		row.copyTitle = filtered[i].title
		row.copyText = joinNonEmpty("\n", filtered[i].title, filtered[i].detail)
		row.title.SetText(filtered[i].title)
		row.detail.SetText(filtered[i].detail)
		row.copyBtn.SetTooltipText(a.tr("row.copyTip", filtered[i].title))
	}
	for _, row := range a.wifiScanRows[shown:] {
		row.root.SetVisible(false)
	}
	if shown == 0 {
		a.wifiScanEmpty.SetText(a.noMatchesText(a.wifiQuery))
		a.wifiScanEmpty.RemoveCSSClass("bad")
		a.wifiScanEmpty.AddCSSClass("dim")
		a.wifiScanEmpty.SetVisible(true)
	} else {
		a.wifiScanEmpty.SetVisible(false)
	}
}

func (a *app) runWifiScan() {
	if a.wifiScanning || a.wifiScanBtn == nil {
		return
	}
	if a.prov.Wifi == nil {
		a.setWifiScanHint(a.tr("wifi.unsupported"), true)
		return
	}
	names := append([]string(nil), a.wifiIfaceNames...)
	if len(names) == 0 {
		a.setWifiScanHint(a.tr("wifi.noHardware"), true)
		return
	}
	btn := a.wifiScanBtn
	a.wifiScanning = true
	a.wifiScanSeq++
	seq := a.wifiScanSeq
	btn.SetSensitive(false)
	a.wifiScanStatus.SetText(a.tr("wifi.scanning"))
	a.wifiScanStatus.SetVisible(true)
	a.wifiScanHint = ""
	a.wifiScanHintBad = false
	a.renderWifiNetworks()

	ctx, cancel := context.WithTimeout(context.Background(), wifiScanJobTimeout)
	a.wifiScanCancel = cancel
	l := a.prefs.Language
	go func() {
		networks, err := a.scanWifiInterfaces(ctx, names)
		cancel()
		gtkui.IdleAdd(func() {
			if !a.wifiScanCurrent(seq, btn) {
				return
			}
			a.wifiScanning = false
			a.wifiScanCancel = nil
			a.wifiScanStatus.SetVisible(false)
			a.wifiScanStatus.SetText("")
			a.setWifiScanEnabled(len(a.wifiIfaceNames) > 0)
			if err != nil {
				a.wifiScanHint = a.wifiScanErrorText(err)
				a.wifiScanHintBad = true
				a.renderWifiNetworks()
				return
			}
			a.wifiNetworks = networks
			if len(networks) == 0 {
				a.wifiScanHint = l.t("wifi.scanNone")
				a.wifiScanHintBad = false
			} else {
				a.wifiScanHint = ""
				a.wifiScanHintBad = false
			}
			a.renderWifiNetworks()
		})
	}()
}

// scanWifiInterfaces scans each interface, merges networks by BSSID and sorts
// the strongest first. Partial failures are ignored when another scan succeeds.
func (a *app) scanWifiInterfaces(ctx context.Context, names []string) ([]domain.WifiNetwork, error) {
	if a.prov.Wifi == nil {
		return nil, platform.ErrNotSupported
	}
	var merged []domain.WifiNetwork
	seen := make(map[string]int)
	var firstErr error
	for _, name := range names {
		if ctx.Err() != nil {
			break
		}
		nets, err := a.prov.Wifi.Scan(ctx, name)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, n := range nets {
			key := strings.ToLower(n.BSSID)
			if key == "" {
				key = strings.ToLower(n.SSID) + "|" + strconv.Itoa(n.FrequencyMHz)
			}
			if idx, ok := seen[key]; ok {
				if n.SignalDBM > merged[idx].SignalDBM {
					merged[idx] = n
				}
				continue
			}
			seen[key] = len(merged)
			merged = append(merged, n)
		}
	}
	if len(merged) == 0 && firstErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, firstErr
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Quality != merged[j].Quality {
			return merged[i].Quality > merged[j].Quality
		}
		if merged[i].SignalDBM != merged[j].SignalDBM {
			return merged[i].SignalDBM > merged[j].SignalDBM
		}
		if merged[i].SSID != merged[j].SSID {
			return merged[i].SSID < merged[j].SSID
		}
		return merged[i].BSSID < merged[j].BSSID
	})
	return merged, nil
}

func (a *app) wifiScanErrorText(err error) string {
	switch {
	case errors.Is(err, platform.ErrWifiPermission):
		return a.tr("wifi.needPermission")
	case errors.Is(err, platform.ErrWifiDown):
		return a.tr("wifi.ifaceDown")
	case errors.Is(err, platform.ErrNotSupported):
		return a.tr("wifi.unsupported")
	case errors.Is(err, context.DeadlineExceeded):
		return a.tr("wifi.scanTimeout")
	default:
		return a.tr("wifi.scanError", err.Error())
	}
}
