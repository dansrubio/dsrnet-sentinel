// modules/app/style_test.go
// Tests for the theme catalog, CSS generation and chart colours.
// Depends only on the standard library; no window is opened.
package main

import (
	"regexp"
	"strings"
	"testing"
)

var colorKey = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// themeCatalog is the list of selectable themes requested for the UI, in
// display order, and whether each one is dark.
var themeCatalog = []struct {
	id   string
	dark bool
}{
	{"oled", true}, {"matrix", true}, {"summer", false}, {"winter", false},
	{"pinky", false}, {"cyberpunk", true}, {"dracula", true}, {"nord", true},
	{"tokyo-night", true}, {"sunset", true}, {"sunrise", false}, {"forest", true},
	{"ocean", true}, {"lavender", false}, {"rose-gold", false}, {"cherry", false},
	{"coffee", false}, {"mocha", true}, {"mint", false}, {"peach", false},
	{"sakura", false}, {"amber", true}, {"neon", true}, {"ghost", false},
	{"carbon", true}, {"arctic", false}, {"blood", true}, {"royal", true},
	{"galaxy", true}, {"aurora", true}, {"desert", false}, {"tropical", false},
	{"candy", false}, {"plasma", true}, {"slate", true}, {"lemon", false},
	{"midnight", true}, {"ruby", true}, {"sapphire", true}, {"peacock", true},
}

func TestThemeChoicesCatalog(t *testing.T) {
	if len(themeChoices) != len(themeCatalog)+1 || themeChoices[0] != "auto" {
		t.Fatalf("themeChoices = %q, want auto plus %d themes", themeChoices, len(themeCatalog))
	}
	for i, tc := range themeCatalog {
		if got := themeChoices[i+1]; got != tc.id {
			t.Errorf("themeChoices[%d] = %q, want %q", i+1, got, tc.id)
		}
	}
	for _, removed := range []string{"light", "dark", "oled-matrix"} {
		for _, choice := range themeChoices {
			if choice == removed {
				t.Errorf("themeChoices still offers %q", removed)
			}
		}
	}
}

func TestThemesCoverEveryChoice(t *testing.T) {
	keys := []string{"bg", "surface", "sidebar", "border", "text", "muted",
		"accent", "on_accent", "hover", "good", "danger", "warn", "rx", "tx"}
	seen := make(map[string]string)
	for _, choice := range themeChoices {
		if choice == "auto" {
			continue
		}
		spec := resolveTheme(choice, false)
		if spec.ID != choice {
			t.Errorf("resolveTheme(%q) returned theme %q", choice, spec.ID)
		}
		if prev, dup := seen[spec.ID]; dup {
			t.Errorf("theme %q is selected twice (%s)", spec.ID, prev)
		}
		seen[spec.ID] = choice
		if len(spec.Colors) != len(keys) {
			t.Errorf("theme %q has %d colours, want %d", choice, len(spec.Colors), len(keys))
		}
		for _, key := range keys {
			colour, ok := spec.Colors[key]
			if !ok {
				t.Errorf("theme %q is missing colour %q", choice, key)
				continue
			}
			if !colorKey.MatchString(colour) {
				t.Errorf("theme %q colour %q = %q, want #rrggbb", choice, key, colour)
			}
			if !strings.Contains(stylesheet(spec), "@define-color "+key+" "+colour+";") {
				t.Errorf("stylesheet(%q) does not define %s %s", choice, key, colour)
			}
		}
		first, second, grid := chartPalette(spec)
		if first != spec.Colors["rx"] || second != spec.Colors["tx"] || grid != spec.Colors["border"] {
			t.Errorf("chartPalette(%q) = %q, %q, %q", choice, first, second, grid)
		}
		if pair, ok := catalog["theme."+choice]; !ok || pair[0] == "" || pair[1] == "" {
			t.Errorf("missing Spanish/English label for theme %q", choice)
		}
	}
	for _, tc := range themeCatalog {
		if _, ok := seen[tc.id]; !ok {
			t.Errorf("themeChoices is missing %q", tc.id)
		}
	}
	if _, ok := catalog["theme.auto"]; !ok {
		t.Errorf("missing label for theme.auto")
	}
}

func TestThemeResolution(t *testing.T) {
	if got := resolveTheme("auto", false).ID; got != "light" {
		t.Errorf("auto with light system = %q, want light", got)
	}
	if got := resolveTheme("auto", true).ID; got != "dark" {
		t.Errorf("auto with dark system = %q, want dark", got)
	}
	if got := resolveTheme("does-not-exist", true).ID; got != "light" {
		t.Errorf("unknown theme = %q, want light fallback", got)
	}
	for _, tc := range themeCatalog {
		spec := resolveTheme(tc.id, false)
		if spec.Dark != tc.dark {
			t.Errorf("theme %q Dark = %v, want %v", tc.id, spec.Dark, tc.dark)
		}
		if got := resolveTheme(tc.id, true).ID; got != tc.id {
			t.Errorf("explicit theme %q followed system preference to %q", tc.id, got)
		}
	}
}

func TestStylesheetThemeDotsAndAnimations(t *testing.T) {
	light := resolveTheme("auto", false)
	css := stylesheet(light)
	if !strings.Contains(css, ".theme-dot-oled { background-color: "+themes["oled"].Colors["accent"]+"; }") {
		t.Errorf("stylesheet lacks the OLED theme dot colour")
	}
	if !strings.Contains(css, ".theme-dot-auto { background-color: "+themes["light"].Colors["accent"]+"; }") {
		t.Errorf("stylesheet lacks the automatic theme dot colour")
	}
	for _, tc := range themeCatalog {
		want := ".theme-dot-" + tc.id + " { background-color: " + themes[tc.id].Colors["accent"] + "; }"
		if !strings.Contains(css, want) {
			t.Errorf("stylesheet missing dot rule %q", want)
		}
	}
	for _, rule := range []string{
		"transition-property:", "transition-duration:", ":active", ".social-link", ".avatar",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("stylesheet missing %q", rule)
		}
	}
}
