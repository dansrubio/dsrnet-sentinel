// modules/app/security.go
// Security monitor page: socket summary, explicit observations and classified connections.
// Used by window.go; depends on sections.go helpers, text.go, gtkui, modules/security and the standard library.

package main

import (
	"strconv"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/security"
)

type findingRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
}

func newFindingRow() findingRowW {
	root := card()
	row := findingRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "")}
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

// buildSecurity creates the Security page with counts, observations and sockets.
func (a *app) buildSecurity() *gtkui.Box {
	box := a.page("security")
	box.Append(newWrapLabel(a.tr("security.intro"), "dim"))

	tiles := gtkui.NewFlowBox()
	tileSpecs := []struct {
		titleKey string
		dst      **gtkui.Label
	}{
		{"security.listen", &a.secListen},
		{"security.inbound", &a.secInbound},
		{"security.outbound", &a.secOutbound},
		{"security.local", &a.secLocal},
	}
	for _, spec := range tileSpecs {
		tile, value := metricTile(a.tr(spec.titleKey), "accent")
		tile.SetHExpand(true)
		*spec.dst = value
		tiles.Append(tile)
	}
	box.Append(tiles)
	a.secSummary = newLabel("", "dim")
	box.Append(a.secSummary)

	box.Append(newLabel(a.tr("security.findingsTitle"), "section-title"))
	a.secFindingBox = gtkui.NewBox(true, 8)
	box.Append(a.secFindingBox)
	a.secFindingEmpty = newWrapLabel(a.tr("security.noFindings"), "dim")
	box.Append(a.secFindingEmpty)

	box.Append(newLabel(a.tr("security.connectionsTitle"), "section-title"))
	a.secConnSummary = newLabel("", "dim")
	box.Append(a.secConnSummary)
	a.secConnBox = gtkui.NewBox(true, 8)
	box.Append(a.secConnBox)
	a.secConnEmpty = newWrapLabel(a.tr("security.connEmpty"), "dim")
	box.Append(a.secConnEmpty)
	return box
}

// updateSecurity analyzes the sockets already read by updateConnections.
func (a *app) updateSecurity() {
	if a.secSummary == nil {
		return
	}
	if a.connErr != nil {
		a.secSummary.SetText("")
		a.secListen.SetText("—")
		a.secInbound.SetText("—")
		a.secOutbound.SetText("—")
		a.secLocal.SetText("—")
		for _, row := range a.secFindingRows {
			row.root.SetVisible(false)
		}
		a.secFindingEmpty.SetText(a.tr("connections.error", a.connErr.Error()))
		a.secFindingEmpty.SetVisible(true)
		for _, row := range a.secConnRows {
			row.root.SetVisible(false)
		}
		a.secConnSummary.SetText("")
		a.secConnEmpty.SetText(a.tr("connections.error", a.connErr.Error()))
		a.secConnEmpty.SetVisible(true)
		return
	}
	report := security.Analyze(a.conns)
	l := a.prefs.Language
	a.secSummary.SetText(a.tr("security.summary", report.Total))
	a.secListen.SetText(strconv.Itoa(report.Listening))
	a.secInbound.SetText(strconv.Itoa(report.Inbound))
	a.secOutbound.SetText(strconv.Itoa(report.Outbound))
	a.secLocal.SetText(strconv.Itoa(report.Local))

	for i, f := range report.Findings {
		for i >= len(a.secFindingRows) {
			row := newFindingRow()
			a.secFindingRows = append(a.secFindingRows, row)
			a.secFindingBox.Append(row.root)
		}
		row := a.secFindingRows[i]
		row.root.SetVisible(true)
		setSeverityClass(row.root, f.Severity)
		row.title.SetText(l.securityFindingTitle(f))
		row.detail.SetText(l.securityFindingDetail(f))
	}
	for _, row := range a.secFindingRows[len(report.Findings):] {
		row.root.SetVisible(false)
	}
	a.secFindingEmpty.SetText(a.tr("security.noFindings"))
	a.secFindingEmpty.SetVisible(len(report.Findings) == 0)

	shown := len(report.Connections)
	if shown > maxConnectionRows {
		shown = maxConnectionRows
	}
	summary := a.tr("connections.summary", len(report.Connections))
	if shown < len(report.Connections) {
		summary = joinNonEmpty(" · ", summary, a.tr("connections.truncated", maxConnectionRows))
	}
	a.secConnSummary.SetText(summary)
	for i := 0; i < shown; i++ {
		for i >= len(a.secConnRows) {
			row := newPlainConnRow()
			a.secConnRows = append(a.secConnRows, row)
			a.secConnBox.Append(row.root)
		}
		row := a.secConnRows[i]
		row.root.SetVisible(true)
		item := report.Connections[i]
		row.title.SetText(l.securityConnTitle(item.Direction, item.Connection))
		row.detail.SetText(l.connectionDetail(item.Connection))
	}
	for _, row := range a.secConnRows[shown:] {
		row.root.SetVisible(false)
	}
	a.secConnEmpty.SetText(a.tr("security.connEmpty"))
	a.secConnEmpty.SetVisible(len(report.Connections) == 0)
}
