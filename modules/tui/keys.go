// modules/tui/keys.go
// Keybindings of the TUI: tab navigation, scrolling, refresh, help and quit.
// Depends on bubbles/key and bubbletea key messages.

package tui

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// keyMap holds every binding the model reacts to.
type keyMap struct {
	Quit       key.Binding
	Help       key.Binding
	Refresh    key.Binding
	Tab        key.Binding
	ShiftTab   key.Binding
	ScrollUp   key.Binding
	ScrollDown key.Binding
	Tab1       key.Binding
	Tab2       key.Binding
	Tab3       key.Binding
	Tab4       key.Binding
	Tab5       key.Binding
	Tab6       key.Binding
}

// defaultKeys builds the standard keymap of the TUI.
func defaultKeys() keyMap {
	return keyMap{
		Quit:       key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Help:       key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Refresh:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Tab:        key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next tab")),
		ShiftTab:   key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous tab")),
		ScrollUp:   key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("up/k", "scroll up")),
		ScrollDown: key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("down/j", "scroll down")),
		Tab1:       key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "summary tab")),
		Tab2:       key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "network tab")),
		Tab3:       key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "diagnostics tab")),
		Tab4:       key.NewBinding(key.WithKeys("4"), key.WithHelp("4", "devices tab")),
		Tab5:       key.NewBinding(key.WithKeys("5"), key.WithHelp("5", "usage tab")),
		Tab6:       key.NewBinding(key.WithKeys("6"), key.WithHelp("6", "alerts tab")),
	}
}

// ShortHelp returns the footer fragments, in display order. The view layer
// joins them (with " · ") and applies the footer style.
func (k keyMap) ShortHelp() []string {
	return []string{
		"tab: next",
		"1-6: jump",
		"↑↓: scroll",
		"r: refresh",
		"?: help",
		"q: quit",
	}
}

// tabIndex reports which tab (0-based) a Tab1..Tab6 binding selects.
func (k keyMap) tabIndex(msg tea.KeyMsg) (int, bool) {
	bindings := []key.Binding{k.Tab1, k.Tab2, k.Tab3, k.Tab4, k.Tab5, k.Tab6}
	for i, b := range bindings {
		if key.Matches(msg, b) {
			return i, true
		}
	}
	return 0, false
}
