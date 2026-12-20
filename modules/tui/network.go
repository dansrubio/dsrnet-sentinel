// modules/tui/network.go
// Network tab renderer: newest rx/tx rates per interface as a plain table.
// Depends only on the styles and snapshot structs of this package.
package tui

import (
	"fmt"
	"strings"
)

// renderNetwork draws the Network tab from the snapshot.
func renderNetwork(m Model) string {
	if m.network.Err != nil {
		return styleError.Render("network error: " + m.network.Err.Error())
	}
	if len(m.network.Rows) == 0 {
		return styleEmpty.Render("no interface rate data")
	}
	lines := []string{"IFACE       RX (B/s)     TX (B/s)  AT"}
	for _, r := range m.network.Rows {
		lines = append(lines, fmt.Sprintf("%-10s %11.0f %11.0f  %s",
			r.Iface, r.RxRate, r.TxRate, r.At.Format("15:04:05")))
	}
	return strings.Join(lines, "\n")
}
