// modules/tui/diagnostics.go
// Diagnostics tab renderer: newest ping probe result per target.
// Depends only on the styles and snapshot structs of this package.
package tui

import (
	"fmt"
	"strings"
)

// renderDiagnostics draws the Diagnostics tab from the snapshot.
func renderDiagnostics(m Model) string {
	if m.diagnostics.Err != nil {
		return styleError.Render("diagnostics error: " + m.diagnostics.Err.Error())
	}
	if len(m.diagnostics.Rows) == 0 {
		return styleEmpty.Render("no probe data (ping targets configured?)")
	}
	lines := []string{"TARGET          OK   RTT (ms)  JITTER (ms)  LOSS %  AT"}
	for _, r := range m.diagnostics.Rows {
		ok := "no"
		if r.OK {
			ok = "yes"
		}
		lines = append(lines, fmt.Sprintf("%-14s  %-3s %8.0f %11.0f %7.0f%%  %s",
			r.Target, ok, r.RTTMs, r.JitterMs, r.LossPct, r.At.Format("15:04:05")))
	}
	return strings.Join(lines, "\n")
}
