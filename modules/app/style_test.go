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

// TestThemeCatalog checks that the light and dark bases combine with every
// simple colour palette into a unique canonical identifier.
func TestThemeCatalog(t *testing.T) {
	if len(themeBases) != 2 || themeBases[0] != "light" || themeBases[1] != "dark" {
		t.Fatalf("themeBases = %q, want [light dark]", themeBases)
	}
	if len(paletteChoices) == 0 || len(paletteChoices) > 12 {
		t.Fatalf("paletteChoices = %q, want a short list of colours", paletteChoices)
	}
	seen := make(map[string]bool)
	for _, base := range themeBases {
		for _, palette := range paletteChoices {
			id := themeID(base, palette)
			if seen[id] {
				t.Errorf("duplicate theme identifier %q", id)
			}
			seen[id] = true
			spec := resolveTheme(id)
			if spec.ID != id || spec.Base != base || spec.Palette != palette {
				t.Errorf("resolveTheme(%q) = %+v", id, spec)
			}
			if spec.Dark != (base == "dark") {
				t.Errorf("resolveTheme(%q).Dark = %v", id, spec.Dark)
			}
			if pair, ok := catalog["theme."+base]; !ok || pair[0] == "" || pair[1] == "" {
				t.Errorf("missing label for base theme %q", base)
			}
			if pair, ok := catalog["palette."+palette]; !ok || pair[0] == "" || pair[1] == "" {
				t.Errorf("missing label for palette %q", palette)
			}
		}
	}
	if !seen[defaultThemeID] {
		t.Errorf("defaultThemeID %q is not a valid combination", defaultThemeID)
	}
}

func TestThemeColorsComplete(t *testing.T) {
	keys := []string{"bg", "surface", "sidebar", "border", "text", "muted",
		"accent", "on_accent", "hover", "good", "danger", "warn", "rx", "tx"}
	for _, base := range themeBases {
		for _, palette := range paletteChoices {
			id := themeID(base, palette)
			spec := resolveTheme(id)
			if len(spec.Colors) != len(keys) {
				t.Errorf("theme %q has %d colours, want %d", id, len(spec.Colors), len(keys))
			}
			css := stylesheet(spec)
			for _, key := range keys {
				colour, ok := spec.Colors[key]
				if !ok {
					t.Errorf("theme %q is missing colour %q", id, key)
					continue
				}
				if !colorKey.MatchString(colour) {
					t.Errorf("theme %q colour %q = %q, want #rrggbb", id, key, colour)
				}
				if !strings.Contains(css, "@define-color "+key+" "+colour+";") {
					t.Errorf("stylesheet(%q) does not define %s %s", id, key, colour)
				}
			}
			first, second, grid := chartPalette(spec)
			if first != spec.Colors["rx"] || second != spec.Colors["tx"] || grid != spec.Colors["border"] {
				t.Errorf("chartPalette(%q) = %q, %q, %q", id, first, second, grid)
			}
		}
	}
}

func TestThemeMigration(t *testing.T) {
	if got := resolveTheme("does-not-exist").ID; got != defaultThemeID {
		t.Errorf("unknown theme = %q, want %q", got, defaultThemeID)
	}
	for old, want := range map[string]string{
		"auto": "light-blue", "light": "light-blue", "dark": "dark-blue",
		"oled": "dark-gray", "matrix": "dark-green", "oled-matrix": "dark-green",
		"forest": "dark-green", "neon": "dark-green", "sunset": "dark-orange",
		"blood": "dark-red", "ghost": "light-gray",
	} {
		if got := normalizeThemeID(old); got != want {
			t.Errorf("normalizeThemeID(%q) = %q, want %q", old, got, want)
		}
	}
	for _, legacy := range legacyThemes {
		if spec := resolveTheme(legacy); spec.ID != legacy {
			t.Errorf("legacy target %q resolves to %q", legacy, spec.ID)
		}
	}
	for _, base := range themeBases {
		for _, palette := range paletteChoices {
			id := themeID(base, palette)
			if got := normalizeThemeID(id); got != id {
				t.Errorf("normalizeThemeID(%q) = %q", id, got)
			}
		}
	}
	if got := paletteAccent("missing", false); got != palettes[defaultThemePalette].light.accent {
		t.Errorf("unknown palette accent = %q", got)
	}
}

func TestDonutPalette(t *testing.T) {
	for _, base := range themeBases {
		for _, palette := range paletteChoices {
			spec := resolveTheme(themeID(base, palette))
			colors := donutPalette(spec)
			if len(colors) != maxProcessSlices+1 {
				t.Fatalf("donutPalette(%q) has %d colours, want %d", spec.ID, len(colors), maxProcessSlices+1)
			}
			for i, colour := range colors {
				if !colorKey.MatchString(colour) {
					t.Errorf("donutPalette(%q)[%d] = %q, want #rrggbb", spec.ID, i, colour)
				}
			}
			if colors[0] != spec.Colors["accent"] {
				t.Errorf("donutPalette(%q)[0] = %q, want accent %q", spec.ID, colors[0], spec.Colors["accent"])
			}
		}
	}
}

func TestStylesheetRules(t *testing.T) {
	css := stylesheet(resolveTheme(defaultThemeID))
	for _, rule := range []string{
		"transition-property:", "transition-duration:", ":active", ".social-link",
		".avatar", ".chart-card", ".metric-tile", ".selected",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("stylesheet missing %q", rule)
		}
	}
	if strings.Contains(css, ".theme-dot") {
		t.Errorf("stylesheet still contains the old CSS theme dots")
	}
}
