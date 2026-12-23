// modules/app/capture.go
// Live packet capture session, PCAP file save/load and packet/protocol views.
// Used by window.go and traffic.go; depends on modules/platform, modules/packets, modules/dashboard and gtkui.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/packets"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

const (
	maxCaptureFrames = 500
	maxPacketRows    = 200
	captureQueueSize = 512
)

var errNoCaptureInterface = errors.New("capture: no interface selected")

type captureEvent struct {
	frame packets.Frame
	err   error
}

type packetRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
	copyBtn       *gtkui.Button
	copyTitle     string
	copyText      string
}

type protoRowW struct {
	root          *gtkui.Box
	title, detail *gtkui.Label
}

// defaultPCAPPath is the suggested file inside the application data
// directory. Without a data directory it falls back to the current folder.
func defaultPCAPPath(dataDir string) string {
	if dataDir == "" {
		return "capture.pcap"
	}
	return filepath.Join(dataDir, "captures", "capture.pcap")
}

// savePCAPFile writes frames atomically: a temporary file in the target
// directory is renamed into place so an interrupted save never leaves a
// half-written capture under the final name.
func savePCAPFile(path string, frames []packets.Frame) error {
	if len(frames) == 0 {
		return errors.New("pcap: no packets to save")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("pcap: create directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".capture-*.pcap")
	if err != nil {
		return fmt.Errorf("pcap: create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := packets.WritePCAP(tmp, frames); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("pcap: close temporary file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("pcap: move file into place: %w", err)
	}
	return nil
}

// loadPCAPFile reads the newest maxCaptureFrames frames of a classic PCAP
// file and returns them with the total number of frames in the file. Old
// frames are skipped while streaming, so huge files do not exhaust memory.
func loadPCAPFile(path string) ([]packets.Frame, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("pcap: open: %w", err)
	}
	defer f.Close()
	frames, total, err := packets.ReadPCAPTail(f, maxCaptureFrames)
	if err != nil {
		return nil, 0, err
	}
	return frames, total, nil
}

// selectedCaptureIface returns the interface currently chosen in the
// dropdown, or "" when the list is empty.
func (a *app) selectedCaptureIface() string {
	if a.captureIfaceDrop == nil {
		return ""
	}
	i := a.captureIfaceDrop.Selected()
	if i < 0 || i >= len(a.captureIfaceNames) {
		return ""
	}
	return a.captureIfaceNames[i]
}

// startCapture opens a raw capture socket and starts the reader goroutine.
// Frames arrive through captureEvents and are drained by the central tick.
func (a *app) startCapture() {
	if a.captureRunning {
		return
	}
	iface := a.selectedCaptureIface()
	if iface == "" {
		a.captureErr = errNoCaptureInterface
		a.refreshCaptureStatus()
		return
	}
	cap, err := platform.OpenCapture(iface)
	if err != nil {
		a.captureErr = err
		a.refreshCaptureStatus()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan captureEvent, captureQueueSize)
	a.captureCancel = cancel
	a.captureEvents = events
	a.captureIface = iface
	a.captureRunning = true
	a.captureFrames = nil
	a.captureTotal = 0
	a.captureErr = nil
	go func() {
		defer cap.Close()
		for {
			data, at, err := cap.Read(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				if errors.Is(err, platform.ErrCaptureTimeout) {
					continue
				}
				select {
				case events <- captureEvent{err: err}:
				case <-ctx.Done():
				}
				return
			}
			frame := packets.Frame{Time: at, Interface: iface, Data: data, OriginalLength: len(data)}
			select {
			case events <- captureEvent{frame: frame}:
			case <-ctx.Done():
				return
			}
		}
	}()
	a.updateCaptureControls()
	a.updatePacketViews()
}

// stopCapture cancels the reader goroutine. The channel is not closed: the
// reader observes ctx.Done and exits on its own.
func (a *app) stopCapture() {
	if a.captureCancel != nil {
		a.captureCancel()
		a.captureCancel = nil
	}
	a.captureEvents = nil
	a.captureRunning = false
	a.captureIface = ""
	a.updateCaptureControls()
}

// drainCapture collects pending capture events without blocking. It runs on
// every tick even when the data refresh is paused, so the live view keeps
// moving while the database reload is stopped.
func (a *app) drainCapture() {
	if a.captureEvents == nil {
		return
	}
	changed := false
loop:
	for {
		select {
		case ev := <-a.captureEvents:
			if ev.err != nil {
				a.captureErr = ev.err
				a.stopCapture()
				changed = true
				break loop
			}
			a.captureTotal++
			a.captureFrames = append(a.captureFrames, ev.frame)
			if len(a.captureFrames) > maxCaptureFrames {
				a.captureFrames = a.captureFrames[len(a.captureFrames)-maxCaptureFrames:]
			}
			changed = true
		default:
			break loop
		}
	}
	if changed {
		a.updatePacketViews()
	}
}

// refreshCaptureStatus explains the capture state: permission problem,
// unsupported platform, running interface or idle.
func (a *app) refreshCaptureStatus() {
	if a.captureStatus == nil {
		return
	}
	status, class := a.tr("packets.idle"), "dim"
	switch {
	case errors.Is(a.captureErr, errNoCaptureInterface):
		status, class = a.tr("packets.interfaceEmpty"), "bad"
	case errors.Is(a.captureErr, platform.ErrCapturePermission):
		status, class = a.tr("packets.permission"), "bad"
	case errors.Is(a.captureErr, platform.ErrNotSupported):
		status, class = a.tr("packets.unsupported"), "bad"
	case a.captureErr != nil:
		status, class = a.tr("packets.error", a.captureErr.Error()), "bad"
	case a.captureRunning:
		status, class = a.tr("packets.running", a.captureIface), "ok"
	}
	a.captureStatus.SetText(status)
	for _, c := range []string{"dim", "ok", "bad"} {
		a.captureStatus.RemoveCSSClass(c)
	}
	a.captureStatus.AddCSSClass(class)
}

// updateCaptureControls enables or disables the capture buttons and refreshes
// the status line.
func (a *app) updateCaptureControls() {
	if a.captureStartBtn != nil {
		a.captureStartBtn.SetSensitive(!a.captureRunning)
	}
	if a.captureStopBtn != nil {
		a.captureStopBtn.SetSensitive(a.captureRunning)
	}
	if a.captureIfaceDrop != nil {
		a.captureIfaceDrop.SetSensitive(!a.captureRunning)
	}
	a.refreshCaptureStatus()
}

// updateCaptureInterfaces refreshes the interface dropdown from the snapshot.
// Non-loopback interfaces come first and the previous selection is kept.
func (a *app) updateCaptureInterfaces(snap dashboard.Snapshot) {
	names := make([]string, 0, len(snap.Interfaces))
	for _, f := range snap.Interfaces {
		if !strings.HasPrefix(f.Iface, "lo") {
			names = append(names, f.Iface)
		}
	}
	for _, f := range snap.Interfaces {
		if strings.HasPrefix(f.Iface, "lo") {
			names = append(names, f.Iface)
		}
	}
	if len(names) == len(a.captureIfaceNames) {
		same := true
		for i := range names {
			if names[i] != a.captureIfaceNames[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	prev := a.selectedCaptureIface()
	a.captureIfaceNames = names
	if a.captureIfaceDrop != nil {
		// A changed interface list swaps in a fresh drop-down widget; the old
		// one is removed so stale models never linger in the widget tree.
		if a.captureIfaceSlot != nil {
			a.captureIfaceSlot.Remove(a.captureIfaceDrop)
		}
		a.captureIfaceDrop = nil
	}
	if a.captureIfaceSlot == nil || len(names) == 0 {
		return
	}
	drop := gtkui.NewDropDown(names)
	drop.SetHExpand(true)
	drop.SetSensitive(!a.captureRunning)
	sel := 0
	for i, name := range names {
		if name == prev {
			sel = i
			break
		}
	}
	drop.SetSelected(sel)
	a.captureIfaceSlot.Append(drop)
	a.captureIfaceDrop = drop
}

// clearBuffer stops a running capture and empties the packet buffer so the
// tables, chart and PCAP summary start from zero.
func (a *app) clearBuffer() {
	if a.captureRunning {
		a.stopCapture()
	}
	a.captureFrames = nil
	a.captureTotal = 0
	a.captureErr = nil
	a.updatePacketViews()
	a.updateCaptureControls()
	if a.captureStatus != nil {
		a.captureStatus.SetText(a.tr("packets.clearDone"))
		for _, c := range []string{"dim", "ok", "bad"} {
			a.captureStatus.RemoveCSSClass(c)
		}
		a.captureStatus.AddCSSClass("ok")
	}
}

// updatePacketViews renders the packet list, protocol chart, protocol summary
// and PCAP buffer line from captureFrames. It is safe to call while some pages
// are not built.
func (a *app) updatePacketViews() {
	l := a.prefs.Language
	total := len(a.captureFrames)
	sum := packets.Summarize(a.captureFrames)

	if a.pktBox != nil {
		matched := 0
		for i := total - 1; i >= 0; i-- {
			p := packets.Parse(a.captureFrames[i])
			title := l.packetTitle(p)
			detail := l.packetDetail(p)
			if !matchesQuery(a.pktQuery, title, detail, p.Protocol, p.SrcIP, p.DstIP) {
				continue
			}
			if matched >= maxPacketRows {
				matched++
				continue
			}
			for matched >= len(a.pktRows) {
				a.pktRows = append(a.pktRows, a.newPacketRow(matched))
				a.pktBox.Append(a.pktRows[matched].root)
			}
			row := &a.pktRows[matched]
			row.root.SetVisible(true)
			row.copyTitle = title
			row.copyText = joinNonEmpty("\n", title, detail)
			row.title.SetText(title)
			row.detail.SetText(detail)
			row.copyBtn.SetTooltipText(a.tr("row.copyTip", title))
			matched++
		}
		shown := matched
		if shown > maxPacketRows {
			shown = maxPacketRows
		}
		for _, row := range a.pktRows[shown:] {
			row.root.SetVisible(false)
		}
		if a.captureSummary != nil {
			switch {
			case total == 0:
				a.captureSummary.SetText(a.tr("packets.summaryEmpty"))
			case a.captureTotal > total:
				s := a.tr("packets.summary", total, a.captureTotal)
				if strings.TrimSpace(a.pktQuery) != "" {
					s = a.filteredSummary(s, shown, total)
				}
				a.captureSummary.SetText(joinNonEmpty(" · ", s, a.tr("packets.truncated", maxCaptureFrames)))
			default:
				s := a.tr("packets.summary", total, total)
				if strings.TrimSpace(a.pktQuery) != "" {
					s = a.filteredSummary(s, shown, total)
				}
				a.captureSummary.SetText(s)
			}
		}
		if a.pktEmpty != nil {
			switch {
			case total == 0:
				a.pktEmpty.SetText(a.tr("packets.empty"))
				a.pktEmpty.SetVisible(true)
			case matched == 0:
				a.pktEmpty.SetText(a.noMatchesText(a.pktQuery))
				a.pktEmpty.SetVisible(true)
			default:
				a.pktEmpty.SetVisible(false)
			}
		}
	}

	if a.protoBox != nil {
		slices, _ := protocolChartData(sum.Protocols, maxProtocolSlices)
		if a.protoChartCard != nil && a.protoChart != nil {
			a.protoChartCard.SetVisible(len(sum.Protocols) > 0)
			values := make([]float64, len(slices))
			hover := make([]string, len(slices))
			colors := donutPalette(a.theme)
			if a.protoLegendBox != nil {
				for i, sl := range slices {
					values[i] = float64(sl.Bytes)
					hover[i] = l.decimal(sl.Share) + " %"
					for i >= len(a.protoLegendRows) {
						row := newProcessLegendRow()
						a.protoLegendRows = append(a.protoLegendRows, row)
						a.protoLegendBox.Append(row.root)
					}
					row := a.protoLegendRows[i]
					row.root.SetVisible(true)
					row.dot.SetColor(colors[i%len(colors)])
					name := sl.Name
					if sl.Other {
						name = a.tr("protocols.other")
					}
					row.name.SetText(name)
					row.value.SetText(a.tr("processes.chartValue",
						dashboard.FormatBytes(sl.Bytes), l.decimal(sl.Share)))
				}
				for _, row := range a.protoLegendRows[len(slices):] {
					row.root.SetVisible(false)
				}
			}
			a.protoChart.SetHoverLabels(hover)
			a.protoChart.SetSlices(values, dashboard.FormatBytes(sum.TotalBytes))
		}
		filtered := make([]packets.ProtocolStat, 0, len(sum.Protocols))
		for _, ps := range sum.Protocols {
			pct := 0.0
			if sum.TotalBytes > 0 {
				pct = float64(ps.Bytes) * 100 / float64(sum.TotalBytes)
			}
			detail := a.tr("protocols.row", ps.Packets,
				dashboard.FormatBytes(ps.Bytes), l.decimal(pct))
			if matchesQuery(a.protoQuery, ps.Protocol, detail) {
				filtered = append(filtered, ps)
			}
		}
		if a.protoSummary != nil {
			if sum.TotalPackets == 0 {
				a.protoSummary.SetText(a.tr("protocols.summaryEmpty"))
			} else {
				s := a.tr("protocols.summary", sum.TotalPackets,
					dashboard.FormatBytes(sum.TotalBytes))
				if strings.TrimSpace(a.protoQuery) != "" {
					s = a.filteredSummary(s, len(filtered), len(sum.Protocols))
				}
				a.protoSummary.SetText(s)
			}
		}
		for i, ps := range filtered {
			for i >= len(a.protoRows) {
				row := newProtoRow()
				a.protoRows = append(a.protoRows, row)
				a.protoBox.Append(row.root)
			}
			row := a.protoRows[i]
			row.root.SetVisible(true)
			row.title.SetText(ps.Protocol)
			pct := 0.0
			if sum.TotalBytes > 0 {
				pct = float64(ps.Bytes) * 100 / float64(sum.TotalBytes)
			}
			row.detail.SetText(a.tr("protocols.row", ps.Packets,
				dashboard.FormatBytes(ps.Bytes), l.decimal(pct)))
		}
		for _, row := range a.protoRows[len(filtered):] {
			row.root.SetVisible(false)
		}
		if a.protoEmpty != nil {
			if len(sum.Protocols) == 0 {
				a.protoEmpty.SetText(a.tr("protocols.empty"))
				a.protoEmpty.SetVisible(true)
			} else if len(filtered) == 0 {
				a.protoEmpty.SetText(a.noMatchesText(a.protoQuery))
				a.protoEmpty.SetVisible(true)
			} else {
				a.protoEmpty.SetVisible(false)
			}
		}
	}

	if a.pcapSummary != nil {
		if total == 0 {
			a.pcapSummary.SetText(a.tr("pcap.empty"))
		} else {
			a.pcapSummary.SetText(a.tr("pcap.summary", total,
				dashboard.FormatBytes(sum.TotalBytes)))
		}
	}
}

// setPCAPStatus shows the outcome of a save or load action.
func (a *app) setPCAPStatus(text string, isErr bool) {
	if a.pcapStatus == nil {
		return
	}
	a.pcapStatus.SetText(text)
	a.pcapStatus.RemoveCSSClass("bad")
	a.pcapStatus.RemoveCSSClass("dim")
	if isErr {
		a.pcapStatus.AddCSSClass("bad")
	} else {
		a.pcapStatus.AddCSSClass("dim")
	}
}

// savePCAP exports the current buffer to the path written in the PCAP page.
func (a *app) savePCAP() {
	if a.pcapEntry == nil {
		return
	}
	path := strings.TrimSpace(a.pcapEntry.GetText())
	if path == "" {
		a.setPCAPStatus(a.tr("pcap.emptyPath"), true)
		return
	}
	if len(a.captureFrames) == 0 {
		a.setPCAPStatus(a.tr("pcap.empty"), true)
		return
	}
	if err := savePCAPFile(path, a.captureFrames); err != nil {
		a.setPCAPStatus(a.tr("pcap.error", err.Error()), true)
		return
	}
	a.setPCAPStatus(a.tr("pcap.saved", len(a.captureFrames), path), false)
}

// loadPCAP replaces the buffer with a PCAP file. An active capture is
// stopped first; only the newest maxCaptureFrames packets are kept.
func (a *app) loadPCAP() {
	if a.pcapEntry == nil {
		return
	}
	path := strings.TrimSpace(a.pcapEntry.GetText())
	if path == "" {
		a.setPCAPStatus(a.tr("pcap.emptyPath"), true)
		return
	}
	frames, total, err := loadPCAPFile(path)
	if err != nil {
		a.setPCAPStatus(a.tr("pcap.error", err.Error()), true)
		return
	}
	if a.captureRunning {
		a.stopCapture()
	}
	a.captureFrames = frames
	a.captureTotal = total
	a.captureErr = nil
	a.updateCaptureControls()
	a.updatePacketViews()
	if total > maxCaptureFrames {
		a.setPCAPStatus(a.tr("pcap.loadedTruncated", total), false)
	} else {
		a.setPCAPStatus(a.tr("pcap.loaded", total, path), false)
	}
}
