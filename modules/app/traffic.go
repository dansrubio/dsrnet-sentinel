// modules/app/traffic.go
// Pages of the Traffic group: live Packet Analyzer, Protocol Statistics and PCAP Manager.
// Used by window.go; depends on capture.go, sections.go helpers, gtkui and modules/packets.
package main

import (
	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
)

// buildPackets creates the live packet analyzer page: capture controls,
// buffer summary and the list of the newest packets.
func (a *app) buildPackets() *gtkui.Box {
	box := a.page("packets")
	box.Append(newWrapLabel(a.tr("packets.intro"), "dim"))

	controls := titledCard(a.tr("packets.controls"))
	controls.Append(newLabel(a.tr("packets.interface"), "dim"))
	a.captureIfaceSlot = gtkui.NewBox(false, 0)
	controls.Append(a.captureIfaceSlot)
	buttons := gtkui.NewBox(false, 8)
	a.captureStartBtn = gtkui.NewButtonWithLabel(a.tr("packets.start"))
	a.captureStartBtn.ConnectClicked(a.startCapture)
	a.captureStopBtn = gtkui.NewButtonWithLabel(a.tr("packets.stop"))
	a.captureStopBtn.ConnectClicked(a.stopCapture)
	buttons.Append(a.captureStartBtn)
	buttons.Append(a.captureStopBtn)
	controls.Append(buttons)
	a.captureStatus = newWrapLabel("", "dim")
	controls.Append(a.captureStatus)
	controls.Append(newWrapLabel(a.tr("packets.privileges"), "dim"))
	box.Append(controls)

	entry := a.searchEntry(a.pktQuery, func(q string) {
		a.pktQuery = q
		a.updatePacketViews()
	})
	clearBtn := gtkui.NewButtonWithLabel(a.tr("packets.clear"))
	clearBtn.ConnectClicked(a.clearBuffer)
	box.Append(searchToolbar(entry, clearBtn))

	a.captureSummary = newLabel("", "card-title")
	box.Append(a.captureSummary)
	a.pktBox = gtkui.NewBox(true, 8)
	box.Append(a.pktBox)
	a.pktEmpty = newWrapLabel(a.tr("packets.empty"), "dim")
	box.Append(a.pktEmpty)

	a.updateCaptureControls()
	a.updatePacketViews()
	return box
}

// newPacketRow creates one reusable card of the packet list.
func (a *app) newPacketRow(idx int) packetRowW {
	root := card()
	row := packetRowW{root: root, title: newLabel("", "row-title"), detail: newWrapLabel("", "dim")}
	head := gtkui.NewBox(false, 8)
	row.title.SetHExpand(true)
	head.Append(row.title)
	row.copyBtn = a.newCopyChip(
		func() string { return a.pktRows[idx].copyTitle },
		func() string { return a.pktRows[idx].copyText },
	)
	head.Append(row.copyBtn)
	root.Append(head)
	root.Append(row.detail)
	return row
}

// buildProtocols creates the protocol statistics page fed by the current buffer.
func (a *app) buildProtocols() *gtkui.Box {
	box := a.page("protocols")
	box.Append(newWrapLabel(a.tr("protocols.intro"), "dim"))
	a.protoChartCard = titledCard(a.tr("protocols.chartTitle"))
	a.protoChartCard.AddCSSClass("chart-card")
	a.protoChartCard.Append(newWrapLabel(a.tr("protocols.chartSub"), "dim"))
	chartRow := gtkui.NewBox(false, 22)
	a.protoChart = gtkui.NewDonutChart(200)
	colors := donutPalette(a.theme)
	a.protoChart.SetColors(colors, a.theme.Colors["text"], a.theme.Colors["border"])
	chartRow.Append(a.protoChart)
	a.protoLegendBox = gtkui.NewBox(true, 8)
	a.protoLegendBox.SetHExpand(true)
	chartRow.Append(a.protoLegendBox)
	a.protoChartCard.Append(chartRow)
	a.protoChartCard.SetVisible(false)
	box.Append(a.protoChartCard)

	entry := a.searchEntry(a.protoQuery, func(q string) {
		a.protoQuery = q
		a.updatePacketViews()
	})
	box.Append(searchToolbar(entry))
	a.protoSummary = newLabel("", "card-title")
	box.Append(a.protoSummary)
	a.protoBox = gtkui.NewBox(true, 8)
	box.Append(a.protoBox)
	a.protoEmpty = newWrapLabel(a.tr("protocols.empty"), "dim")
	box.Append(a.protoEmpty)
	return box
}

// newProtoRow creates one reusable protocol card with its simple numbers.
func newProtoRow() protoRowW {
	root := card()
	row := protoRowW{root: root, title: newLabel("", "row-title")}
	row.detail = newLabel("", "dim")
	root.Append(row.title)
	root.Append(row.detail)
	return row
}

// buildPCAP creates the PCAP manager page: path field, save/load buttons,
// action status and buffer summary.
func (a *app) buildPCAP() *gtkui.Box {
	box := a.page("pcap")
	box.Append(newWrapLabel(a.tr("pcap.intro"), "dim"))
	block := titledCard(a.tr("pcap.file"))
	block.Append(newLabel(a.tr("pcap.path"), "dim"))
	a.pcapEntry = gtkui.NewEntry(defaultPCAPPath(a.dataDir))
	block.Append(a.pcapEntry)
	buttons := gtkui.NewBox(false, 8)
	saveBtn := gtkui.NewButtonWithLabel(a.tr("pcap.save"))
	saveBtn.ConnectClicked(a.savePCAP)
	loadBtn := gtkui.NewButtonWithLabel(a.tr("pcap.load"))
	loadBtn.ConnectClicked(a.loadPCAP)
	buttons.Append(saveBtn)
	buttons.Append(loadBtn)
	block.Append(buttons)
	a.pcapStatus = newWrapLabel("", "dim")
	block.Append(a.pcapStatus)
	a.pcapSummary = newLabel("", "card-title")
	block.Append(a.pcapSummary)
	block.Append(newWrapLabel(a.tr("pcap.note"), "dim"))
	box.Append(block)
	a.updatePacketViews()
	return box
}
