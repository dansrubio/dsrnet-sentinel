// modules/tui/usage.go
// Usage tab renderer: day/month totals and the month-end projection.
// Depends only on the styles and snapshot structs of this package.
package tui

import (
	"fmt"
	"strings"
)

// renderUsage draws the Usage tab from the snapshot.
func renderUsage(m Model) string {
	if m.usage.Err != nil {
		return styleError.Render("usage error: " + m.usage.Err.Error())
	}
	if len(m.usage.Month.Buckets) == 0 {
		return styleEmpty.Render("no usage data")
	}
	day := m.usage.Day
	month := m.usage.Month
	proj := m.usage.Projection
	lines := []string{
		"Day:",
		fmt.Sprintf("  RX: %s  TX: %s", humanBytes(day.TotalRx), humanBytes(day.TotalTx)),
		"",
		"Month:",
		fmt.Sprintf("  RX: %s  TX: %s", humanBytes(month.TotalRx), humanBytes(month.TotalTx)),
		"",
		"Projection (month end):",
		fmt.Sprintf("  RX: %s  TX: %s  (day %.1f of %d)",
			humanBytes(uint64(proj.ProjRx)), humanBytes(uint64(proj.ProjTx)),
			proj.DaysElapsed, int(proj.DaysInMonth)),
	}
	return strings.Join(lines, "\n")
}
