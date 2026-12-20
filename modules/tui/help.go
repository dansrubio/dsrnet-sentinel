// modules/tui/help.go
// Help overlay of the TUI: tab list and keybindings, toggled with ?.
// Depends only on this package's styles; renders no store data.

package tui

import "strings"

// renderHelp returns the styled help box shown instead of the tab body.
func renderHelp() string {
	lines := []string{
		styleHeader.Render("dsrnet-sentinel TUI — help"),
		"",
		styleHeader.Render("Tabs:"),
		"  Summary, Network, Diagnostics, Devices, Usage, Alerts",
		"",
		styleHeader.Render("Keys:"),
		"  tab / shift+tab   next/previous tab",
		"  1..6              jump to a tab",
		"  ↑/↓ or j/k        scroll within the current tab",
		"  r                 force refresh",
		"  ?                 toggle this help",
		"  q or ctrl+c       quit",
	}
	return styleHelpBox.Render(strings.Join(lines, "\n"))
}
