// modules/app/palette.go
// Command palette, keyboard shortcuts and shortcut-help overlays for Phase 11.
// Used by window.go; depends on shortcuts.go, i18n.go, gtkui and the standard library.
package main

import (
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
)

// maxPaletteRows bounds how many command rows exist in the palette.
const maxPaletteRows = 8

// resetPaletteState drops references to the overlays of the previous content.
func (a *app) resetPaletteState() {
	a.paletteOpen, a.helpOpen = false, false
	a.paletteSel = 0
	a.paletteShown = nil
	a.paletteBackdrop, a.palettePanel, a.paletteEntry = nil, nil, nil
	a.paletteRows, a.paletteRowTitles, a.paletteRowDetails = nil, nil, nil
	a.paletteHint, a.helpPanel = nil, nil
}

// buildPaletteOverlay adds the dimmed backdrop, command palette and shortcut
// help panels above the main content.
func (a *app) buildPaletteOverlay(overlay *gtkui.Overlay) {
	backdrop := gtkui.NewBox(true, 0)
	backdrop.AddCSSClass("palette-backdrop")
	backdrop.SetHExpand(true)
	backdrop.SetVExpand(true)
	backdrop.SetVisible(false)
	overlay.AddOverlay(backdrop)
	a.paletteBackdrop = backdrop

	panel := gtkui.NewBox(true, 10)
	panel.AddCSSClass("palette-panel")
	panel.SetSizeRequest(620, -1)
	panel.SetHAlignCenter()
	panel.SetVAlignCenter()
	panel.SetVisible(false)
	panel.Append(newLabel(a.tr("palette.title"), "palette-title"))

	entry := gtkui.NewEntry("")
	entry.SetPlaceholder(a.tr("palette.placeholder"))
	entry.ConnectChanged(func() {
		a.paletteSel = 0
		a.refreshPaletteResults()
	})
	panel.Append(entry)
	a.paletteEntry = entry

	rowsBox := gtkui.NewBox(true, 4)
	panel.Append(rowsBox)
	for i := 0; i < maxPaletteRows; i++ {
		title := newLabel("", "row-title")
		title.SetHExpand(true)
		detail := newLabel("", "dim")
		content := gtkui.NewBox(false, 10)
		content.Append(title)
		content.Append(detail)
		row := gtkui.NewButton()
		row.SetChild(content)
		row.AddCSSClass("palette-row")
		row.SetVisible(false)
		idx := i
		row.ConnectClicked(func() {
			if idx >= 0 && idx < len(a.paletteShown) {
				a.paletteSel = idx
				a.runSelectedPaletteCommand()
			}
		})
		rowsBox.Append(row)
		a.paletteRows = append(a.paletteRows, row)
		a.paletteRowTitles = append(a.paletteRowTitles, title)
		a.paletteRowDetails = append(a.paletteRowDetails, detail)
	}
	hint := newWrapLabel("", "dim")
	panel.Append(hint)
	a.paletteHint = hint
	overlay.AddOverlay(panel)
	a.palettePanel = panel

	help := gtkui.NewBox(true, 8)
	help.AddCSSClass("palette-panel")
	help.SetSizeRequest(540, -1)
	help.SetHAlignCenter()
	help.SetVAlignCenter()
	help.SetVisible(false)
	help.Append(newLabel(a.tr("help.title"), "palette-title"))
	for _, key := range []string{
		"help.linePalette", "help.lineHelp", "help.lineRefresh", "help.linePause",
		"help.lineNavigate", "help.lineEscape",
	} {
		help.Append(newLabel(a.tr(key), ""))
	}
	help.Append(newWrapLabel(a.tr("help.hint"), "dim"))
	closeBtn := gtkui.NewButtonWithLabel(a.tr("help.close"))
	closeBtn.SetHAlignStart()
	closeBtn.ConnectClicked(func() { a.closeHelp() })
	help.Append(closeBtn)
	overlay.AddOverlay(help)
	a.helpPanel = help
}

// paletteCommands builds the localized command list of the current window.
func (a *app) paletteCommands() []commandDef {
	var commands []commandDef
	for _, group := range navGroups() {
		for _, item := range group.items {
			commands = append(commands, commandDef{
				ID: "nav:" + item.name, Title: a.tr("nav." + item.name),
				Detail: a.tr("tip." + item.name),
			})
		}
	}
	pauseTitle := a.tr("header.pause")
	if a.paused {
		pauseTitle = a.tr("header.resume")
	}
	return append(commands,
		commandDef{ID: "action:refresh", Title: a.tr("header.refresh"),
			Detail: a.tr("palette.cmd.refresh")},
		commandDef{ID: "action:pause", Title: pauseTitle,
			Detail: a.tr("palette.cmd.pause")},
		commandDef{ID: "action:help", Title: a.tr("help.title"),
			Detail: a.tr("palette.cmd.help")},
	)
}

// openPalette shows the command palette and focuses its search field.
func (a *app) openPalette() {
	if a.palettePanel == nil {
		return
	}
	if a.helpPanel != nil {
		a.helpPanel.SetVisible(false)
	}
	a.helpOpen = false
	a.paletteOpen = true
	a.paletteSel = 0
	if a.paletteBackdrop != nil {
		a.paletteBackdrop.SetVisible(true)
	}
	a.palettePanel.SetVisible(true)
	if a.paletteEntry != nil {
		a.paletteEntry.SetText("")
		a.refreshPaletteResults()
		a.paletteEntry.GrabFocus()
	}
}

// closePalette hides the command palette.
func (a *app) closePalette() {
	a.paletteOpen = false
	if a.palettePanel != nil {
		a.palettePanel.SetVisible(false)
	}
	if !a.helpOpen && a.paletteBackdrop != nil {
		a.paletteBackdrop.SetVisible(false)
	}
}

// openHelp shows the keyboard shortcut reference.
func (a *app) openHelp() {
	if a.helpPanel == nil {
		return
	}
	a.closePalette()
	a.helpOpen = true
	if a.paletteBackdrop != nil {
		a.paletteBackdrop.SetVisible(true)
	}
	a.helpPanel.SetVisible(true)
}

// closeHelp hides the keyboard shortcut reference.
func (a *app) closeHelp() {
	a.helpOpen = false
	if a.helpPanel != nil {
		a.helpPanel.SetVisible(false)
	}
	if !a.paletteOpen && a.paletteBackdrop != nil {
		a.paletteBackdrop.SetVisible(false)
	}
}

// refreshPaletteResults filters the command list by the current query.
func (a *app) refreshPaletteResults() {
	if a.paletteEntry == nil {
		return
	}
	query := a.paletteEntry.GetText()
	all := a.paletteCommands()
	filtered := filterCommands(all, query)
	shown := filtered
	if len(shown) > maxPaletteRows {
		shown = shown[:maxPaletteRows]
	}
	a.paletteShown = append([]commandDef(nil), shown...)
	if a.paletteSel >= len(a.paletteShown) {
		a.paletteSel = max(len(a.paletteShown)-1, 0)
	}
	for i, row := range a.paletteRows {
		if i < len(a.paletteShown) {
			cmd := a.paletteShown[i]
			row.SetVisible(true)
			a.paletteRowTitles[i].SetText(cmd.Title)
			a.paletteRowDetails[i].SetText(cmd.Detail)
			row.SetAccessibleLabel(cmd.Title + " — " + cmd.Detail)
		} else {
			row.SetVisible(false)
		}
	}
	a.updatePaletteSelection()
	if a.paletteHint == nil {
		return
	}
	if len(filtered) == 0 {
		a.paletteHint.SetText(a.tr("palette.noResults", query))
	} else {
		a.paletteHint.SetText(a.tr("palette.count", len(filtered)) + " · " +
			a.tr("palette.hint"))
	}
}

// updatePaletteSelection marks the selected row.
func (a *app) updatePaletteSelection() {
	for i, row := range a.paletteRows {
		if i == a.paletteSel && i < len(a.paletteShown) {
			row.AddCSSClass("selected")
		} else {
			row.RemoveCSSClass("selected")
		}
	}
}

// movePaletteSelection moves the highlighted row with wrap-around.
func (a *app) movePaletteSelection(delta int) {
	if len(a.paletteShown) == 0 {
		return
	}
	a.paletteSel = moveSelection(a.paletteSel, len(a.paletteShown), delta)
	a.updatePaletteSelection()
}

// runSelectedPaletteCommand executes the highlighted palette row.
func (a *app) runSelectedPaletteCommand() {
	if a.paletteSel < 0 || a.paletteSel >= len(a.paletteShown) {
		return
	}
	a.runCommand(a.paletteShown[a.paletteSel].ID)
}

// runCommand executes a palette command by id.
func (a *app) runCommand(id string) {
	switch {
	case strings.HasPrefix(id, "nav:"):
		a.closePalette()
		a.showPage(strings.TrimPrefix(id, "nav:"))
	case id == "action:refresh":
		a.closePalette()
		a.refreshNow()
	case id == "action:pause":
		a.closePalette()
		a.togglePause()
	case id == "action:help":
		a.openHelp()
	default:
		a.closePalette()
	}
}

// onKey handles global shortcuts, the open palette and the shortcut help.
func (a *app) onKey(ev gtkui.KeyEvent) bool {
	key := keyEvent{Key: ev.Key, Ctrl: ev.Ctrl, Alt: ev.Alt, Shift: ev.Shift}
	if a.paletteOpen {
		if ev.Ctrl && !ev.Alt && !ev.Shift && normalizeKeyName(ev.Key) == "k" {
			a.closePalette()
			return true
		}
		switch paletteKeyAction(key) {
		case "close":
			a.closePalette()
			return true
		case "up":
			a.movePaletteSelection(-1)
			return true
		case "down":
			a.movePaletteSelection(1)
			return true
		case "run":
			a.runSelectedPaletteCommand()
			return true
		}
		return false
	}
	if a.helpOpen {
		switch normalizeKeyName(ev.Key) {
		case "escape":
			a.closeHelp()
			return true
		case "f1":
			if !ev.Ctrl && !ev.Alt {
				a.closeHelp()
				return true
			}
		}
	}
	switch shortcutActionFor(key) {
	case "palette":
		a.openPalette()
		return true
	case "help":
		a.openHelp()
		return true
	case "refresh":
		a.refreshNow()
		return true
	case "pause":
		a.togglePause()
		return true
	}
	return false
}
