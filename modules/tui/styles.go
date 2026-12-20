// modules/tui/styles.go
// Lipgloss styles of the TUI and small formatting helpers for the tab views.
// Depends on lipgloss and modules/domain; colors adapt to light/dark terminals.
package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

var (
	styleTabActive = lipgloss.NewStyle().Bold(true).Underline(true).
			Foreground(lipgloss.AdaptiveColor{Light: "blue", Dark: "cyan"})
	styleTabInactive = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "244", Dark: "250"})
	styleHeader = lipgloss.NewStyle().Bold(true)
	styleStale  = lipgloss.NewStyle().Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "red", Dark: "red"})
	styleFresh = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "242", Dark: "248"})
	styleFooter = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "242", Dark: "248"})
	styleEmpty = lipgloss.NewStyle().Italic(true).
			Foreground(lipgloss.AdaptiveColor{Light: "244", Dark: "250"})
	styleHelpBox = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
			Padding(1, 2)
	styleError = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "red", Dark: "red"})
	styleSeverityInfo = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "242", Dark: "248"})
	styleSeverityWarning = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "130", Dark: "220"})
	styleSeverityError = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "160", Dark: "196"})
	styleSeverityCritical = lipgloss.NewStyle().Bold(true).
				Foreground(lipgloss.AdaptiveColor{Light: "160", Dark: "196"})
)

// severityStyle returns the style for a severity word in the Alerts tab.
func severityStyle(s domain.Severity) lipgloss.Style {
	switch s {
	case domain.SeverityWarning:
		return styleSeverityWarning
	case domain.SeverityError:
		return styleSeverityError
	case domain.SeverityCritical:
		return styleSeverityCritical
	default:
		return styleSeverityInfo
	}
}

// humanBytes writes n with a binary unit: "0 B", "1023 B", "1.5 KiB", "1.0 GiB".
// Whole bytes have no decimals; every other unit has one. It duplicates the
// helper of modules/report on purpose, to keep modules/tui independent.
func humanBytes(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	v := float64(n)
	i := -1
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	// 1023.96 KiB prints as 1024.0: show it as 1.0 MiB instead.
	if s := fmt.Sprintf("%.1f", v); s == "1024.0" && i < len(units)-1 {
		v, i = 1, i+1
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}
