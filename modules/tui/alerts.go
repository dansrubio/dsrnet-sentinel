// modules/tui/alerts.go
// Alerts tab renderer: open events and recent events within the window.
// Depends on modules/cmdutil and the styles of this package.
package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
)

// alertsViewLimit caps the rendered rows per section; the model keeps all.
const alertsViewLimit = 50

// renderAlerts draws the Alerts tab from the snapshot.
func renderAlerts(m Model) string {
	if m.alerts.Err != nil {
		return styleError.Render("alerts error: " + m.alerts.Err.Error())
	}
	now := m.now()
	var b strings.Builder
	b.WriteString("Open events:\n")
	b.WriteString(alertSection(m.alerts.Open, now, "open for "))
	b.WriteString(fmt.Sprintf("\nRecent events (last %s):\n",
		cmdutil.FormatDuration(m.window)))
	b.WriteString(alertSection(m.alerts.Recent, now, "lasted "))
	return strings.TrimRight(b.String(), "\n")
}

// alertSection renders one bullet list, or the empty placeholder.
func alertSection(rows []alertRow, now time.Time, verb string) string {
	if len(rows) == 0 {
		return styleEmpty.Render("none") + "\n"
	}
	shown := rows
	extra := ""
	if len(rows) > alertsViewLimit {
		shown = rows[:alertsViewLimit]
		extra = fmt.Sprintf("\n+%d more", len(rows)-alertsViewLimit)
	}
	lines := make([]string, 0, len(shown)+1)
	for _, r := range shown {
		sev := severityStyle(r.Severity).Render(string(r.Severity))
		lines = append(lines, fmt.Sprintf("- %s %s started %s · %s%s",
			sev, r.Type, cmdutil.FormatRelative(r.StartedAt, now), verb, r.Duration))
	}
	if extra != "" {
		lines = append(lines, extra)
	}
	return strings.Join(lines, "\n") + "\n"
}
