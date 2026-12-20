// modules/tui/summary.go
// Summary tab renderer: last metric, daemon freshness, counts and geo line.
// Depends on lipgloss, modules/cmdutil and the styles of this package.
package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
)

// summaryLabelWidth is the fixed width of the label column.
const summaryLabelWidth = 22

// renderSummary draws the Summary tab from the snapshot.
func renderSummary(m Model) string {
	if m.summary.Err != nil {
		return styleError.Render("summary error: " + m.summary.Err.Error())
	}
	if m.summary.LastMetricAt.IsZero() {
		return styleEmpty.Render("no metrics yet — is sentineld running?")
	}
	now := m.now()
	daemon := "fresh"
	if m.summary.Stale {
		daemon = "stale"
	}
	lines := []string{
		fieldLine("Last metric:", m.summary.LastMetricAt.Format(time.RFC3339)),
		fieldLine("Last metric age:", cmdutil.FormatRelative(m.summary.LastMetricAt, now)),
		fieldLine("Daemon:", daemon),
		fieldLine("Interfaces active:", fmt.Sprintf("%d", m.summary.IfaceCount)),
		fieldLine("Events (24h):", fmt.Sprintf("%d", m.summary.Events24h)),
		fieldLine("Open events:", fmt.Sprintf("%d", m.summary.EventsOpen)),
	}
	if m.summary.GeoLine != "" {
		lines = append(lines, fieldLine("Location:", m.summary.GeoLine))
	}
	return strings.Join(lines, "\n")
}

// fieldLine renders one "label value" row with a padded bold label.
func fieldLine(label, value string) string {
	return lipgloss.NewStyle().Bold(true).Width(summaryLabelWidth).Render(label) + value
}
