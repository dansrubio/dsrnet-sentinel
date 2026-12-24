// modules/app/shortcuts.go
// Pure keyboard shortcut matching and command-palette filtering for Phase 11.
// Used by window.go and shortcuts_test.go; depends only on the standard library.
package main

import "strings"

// keyEvent is the normalized key received from the GTK key controller.
type keyEvent struct {
	Key              string
	Ctrl, Alt, Shift bool
}

// normalizeKeyName maps GDK key names to a small stable vocabulary.
func normalizeKeyName(name string) string {
	switch name {
	case "Return", "KP_Enter":
		return "enter"
	case "Escape":
		return "escape"
	case "Up":
		return "up"
	case "Down":
		return "down"
	}
	return strings.ToLower(name)
}

// shortcutActionFor returns the global shortcut action of ev, or "".
// Ctrl+K opens the command palette, F1 the shortcut help, Ctrl+R/F5 refresh
// and Ctrl+Shift+P pauses or resumes automatic refresh.
func shortcutActionFor(ev keyEvent) string {
	if ev.Alt {
		return ""
	}
	key := normalizeKeyName(ev.Key)
	if !ev.Ctrl {
		switch key {
		case "f1":
			return "help"
		case "f5":
			return "refresh"
		}
		return ""
	}
	switch {
	case key == "k" && !ev.Shift:
		return "palette"
	case key == "r" && !ev.Shift:
		return "refresh"
	case key == "p" && ev.Shift:
		return "pause"
	}
	return ""
}

// paletteKeyAction returns the navigation key action while the command
// palette is open: close, up, down or run, or "" for ordinary typing.
func paletteKeyAction(ev keyEvent) string {
	if ev.Ctrl || ev.Alt {
		return ""
	}
	switch normalizeKeyName(ev.Key) {
	case "escape":
		return "close"
	case "up":
		return "up"
	case "down":
		return "down"
	case "enter":
		return "run"
	}
	return ""
}

// commandDef is one entry of the command palette.
type commandDef struct {
	ID, Title, Detail string
}

// moveSelection advances a palette selection with wrap-around. An invalid
// current selection starts at the first or last item depending on delta.
func moveSelection(current, count, delta int) int {
	if count <= 0 {
		return -1
	}
	if current < 0 || current >= count {
		if delta < 0 {
			return count - 1
		}
		return 0
	}
	return ((current+delta)%count + count) % count
}

// accentFolder makes Spanish searches work without typing accents.
var accentFolder = strings.NewReplacer(
	"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
	"Á", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u", "Ü", "u", "Ñ", "n",
)

// foldSearch lowercases and removes Spanish diacritics for matching.
func foldSearch(s string) string {
	return accentFolder.Replace(strings.ToLower(s))
}

// filterCommands keeps commands whose title, detail or id contain every
// query token, preserving the original order.
func filterCommands(commands []commandDef, query string) []commandDef {
	tokens := strings.Fields(foldSearch(query))
	if len(tokens) == 0 {
		return append([]commandDef(nil), commands...)
	}
	out := make([]commandDef, 0, len(commands))
	for _, cmd := range commands {
		haystack := foldSearch(cmd.Title + " " + cmd.Detail + " " + cmd.ID)
		ok := true
		for _, token := range tokens {
			if !strings.Contains(haystack, token) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, cmd)
		}
	}
	return out
}
