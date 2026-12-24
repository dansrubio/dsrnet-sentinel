// modules/app/shortcuts_test.go
// Pure tests for shortcut matching, palette navigation and command filtering.
// Used by go test only; depends only on the standard library.
package main

import "testing"

func TestShortcutActionFor(t *testing.T) {
	cases := []struct {
		name string
		ev   keyEvent
		want string
	}{
		{"palette ctrl k", keyEvent{Key: "k", Ctrl: true}, "palette"},
		{"palette uppercase", keyEvent{Key: "K", Ctrl: true}, "palette"},
		{"help f1", keyEvent{Key: "F1"}, "help"},
		{"refresh ctrl r", keyEvent{Key: "r", Ctrl: true}, "refresh"},
		{"refresh f5", keyEvent{Key: "F5"}, "refresh"},
		{"pause ctrl shift p", keyEvent{Key: "p", Ctrl: true, Shift: true}, "pause"},
		{"pause without shift", keyEvent{Key: "p", Ctrl: true}, ""},
		{"ctrl alt k ignored", keyEvent{Key: "k", Ctrl: true, Alt: true}, ""},
		{"plain typing", keyEvent{Key: "k"}, ""},
		{"ctrl k with shift", keyEvent{Key: "k", Ctrl: true, Shift: true}, ""},
	}
	for _, tc := range cases {
		if got := shortcutActionFor(tc.ev); got != tc.want {
			t.Errorf("%s: shortcutActionFor(%+v) = %q, want %q", tc.name, tc.ev, got, tc.want)
		}
	}
}

func TestPaletteKeyAction(t *testing.T) {
	cases := []struct {
		ev   keyEvent
		want string
	}{
		{keyEvent{Key: "Escape"}, "close"},
		{keyEvent{Key: "Up"}, "up"},
		{keyEvent{Key: "Down"}, "down"},
		{keyEvent{Key: "Return"}, "run"},
		{keyEvent{Key: "KP_Enter"}, "run"},
		{keyEvent{Key: "k"}, ""},
		{keyEvent{Key: "Down", Ctrl: true}, ""},
		{keyEvent{Key: "Up", Alt: true}, ""},
	}
	for _, tc := range cases {
		if got := paletteKeyAction(tc.ev); got != tc.want {
			t.Errorf("paletteKeyAction(%+v) = %q, want %q", tc.ev, got, tc.want)
		}
	}
}

func TestMoveSelection(t *testing.T) {
	cases := []struct {
		current, count, delta, want int
	}{
		{0, 3, 1, 1},
		{2, 3, 1, 0},
		{0, 3, -1, 2},
		{1, 0, 1, -1},
		{-1, 3, 1, 0},
		{-1, 3, -1, 2},
		{5, 3, 1, 0},
	}
	for _, tc := range cases {
		if got := moveSelection(tc.current, tc.count, tc.delta); got != tc.want {
			t.Errorf("moveSelection(%d, %d, %d) = %d, want %d",
				tc.current, tc.count, tc.delta, got, tc.want)
		}
	}
}

func TestFilterCommands(t *testing.T) {
	commands := []commandDef{
		{ID: "nav:statistics", Title: "Estadísticas", Detail: "Históricos y picos"},
		{ID: "nav:network", Title: "Red", Detail: "Interfaces y latencia"},
		{ID: "action:refresh", Title: "Actualizar ahora", Detail: "Recarga los datos"},
	}
	if got := filterCommands(commands, ""); len(got) != len(commands) {
		t.Fatalf("empty query returned %d commands, want %d", len(got), len(commands))
	}
	if got := filterCommands(commands, "estadisticas"); len(got) != 1 || got[0].ID != "nav:statistics" {
		t.Errorf("accent-insensitive filter = %+v", got)
	}
	if got := filterCommands(commands, "red latencia"); len(got) != 1 || got[0].ID != "nav:network" {
		t.Errorf("multi-token filter = %+v", got)
	}
	if got := filterCommands(commands, "acción inexistente"); len(got) != 0 {
		t.Errorf("missing filter = %+v, want none", got)
	}
	if got := filterCommands(commands, "REFRESH"); len(got) != 1 || got[0].ID != "action:refresh" {
		t.Errorf("id filter = %+v", got)
	}
}

func TestPaletteCatalogKeys(t *testing.T) {
	for _, group := range navGroups() {
		if gr := catalog[group.title]; gr[0] == "" || gr[1] == "" {
			t.Errorf("missing group title %q", group.title)
		}
		for _, item := range group.items {
			for _, key := range []string{"nav." + item.name, "tip." + item.name} {
				if m := catalog[key]; m[0] == "" || m[1] == "" {
					t.Errorf("missing palette catalog key %q", key)
				}
			}
		}
	}
	for _, key := range []string{
		"palette.title", "palette.placeholder", "palette.hint", "palette.noResults",
		"palette.count", "palette.cmd.refresh", "palette.cmd.pause", "palette.cmd.help",
		"help.title", "help.close", "help.hint", "help.linePalette", "help.lineHelp",
		"help.lineRefresh", "help.linePause", "help.lineNavigate", "help.lineEscape",
	} {
		if m := catalog[key]; m[0] == "" || m[1] == "" {
			t.Errorf("missing Phase 11 catalog key %q", key)
		}
	}
}
