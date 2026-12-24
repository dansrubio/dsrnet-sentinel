// modules/app/style_test.go
// Tests for the theme catalog, CSS generation, extra themes and chart colours.
// Depends only on the standard library; no window is opened.
package main

import (
	"bytes"
	"image/jpeg"
	"regexp"
	"strings"
	"testing"
)

var colorKey = regexp.MustCompile(`^#[0-9a-f]{6}$`)

var allThemeKeys = []string{
	"bg", "surface", "sidebar", "border", "text", "muted",
	"accent", "on_accent", "hover", "good", "danger", "warn", "rx", "tx",
}

// TestThemeCatalog checks that the five ordered bases and automatic option
// combine with every colour palette into a unique canonical identifier.
func TestThemeCatalog(t *testing.T) {
	wantBases := []string{"light", "sepia", "gray", "dark", "oled"}
	if len(themeBases) != len(wantBases) {
		t.Fatalf("themeBases = %q, want %q", themeBases, wantBases)
	}
	for i, want := range wantBases {
		if themeBases[i] != want {
			t.Fatalf("themeBases[%d] = %q, want %q", i, themeBases[i], want)
		}
	}
	if len(themeBaseChoices) != len(themeBases)+1 {
		t.Fatalf("themeBaseChoices = %q, want automatic plus bases", themeBaseChoices)
	}
	for i, base := range themeBaseChoices {
		if pair, ok := catalog["theme."+base]; !ok || pair[0] == "" || pair[1] == "" {
			t.Errorf("missing label for base option %q", base)
		}
		if i > 0 && base != themeBases[i-1] {
			t.Errorf("themeBaseChoices[%d] = %q out of scale order", i, base)
		}
	}
	if len(paletteChoices) < 12 || len(paletteChoices) > 20 {
		t.Fatalf("paletteChoices = %q, want an expanded colour list", paletteChoices)
	}
	seen := make(map[string]bool)
	for _, base := range themeBaseChoices {
		for _, palette := range paletteChoices {
			id := themeID(base, palette)
			if seen[id] {
				t.Errorf("duplicate theme identifier %q", id)
			}
			seen[id] = true
			spec := resolveTheme(id)
			if spec.ID != id || spec.Base != base || spec.Palette != palette || spec.Extra {
				t.Errorf("resolveTheme(%q) = %+v", id, spec)
			}
			if base == "auto" {
				light := resolveThemeFor(id, false)
				dark := resolveThemeFor(id, true)
				if light.Dark || !dark.Dark || light.Base != "auto" || dark.Base != "auto" {
					t.Errorf("auto %q: light=%+v dark=%+v", id, light, dark)
				}
				if light.Colors["bg"] == dark.Colors["bg"] {
					t.Errorf("auto %q did not switch base colours", id)
				}
			} else if spec.Dark != basePalettes[base].dark {
				t.Errorf("resolveTheme(%q).Dark = %v, want %v", id, spec.Dark, basePalettes[base].dark)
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

func checkThemeColors(t *testing.T, spec themeSpec) {
	t.Helper()
	if len(spec.Colors) != len(allThemeKeys) {
		t.Errorf("theme %q has %d colours, want %d", spec.ID, len(spec.Colors), len(allThemeKeys))
	}
	css := stylesheet(spec)
	for _, key := range allThemeKeys {
		colour, ok := spec.Colors[key]
		if !ok {
			t.Errorf("theme %q is missing colour %q", spec.ID, key)
			continue
		}
		if !colorKey.MatchString(colour) {
			t.Errorf("theme %q colour %q = %q, want #rrggbb", spec.ID, key, colour)
		}
		if !strings.Contains(css, "@define-color "+key+" "+colour+";") {
			t.Errorf("stylesheet(%q) does not define %s %s", spec.ID, key, colour)
		}
	}
	first, second, grid := chartPalette(spec)
	if first != spec.Colors["rx"] || second != spec.Colors["tx"] || grid != spec.Colors["border"] {
		t.Errorf("chartPalette(%q) = %q, %q, %q", spec.ID, first, second, grid)
	}
}

func TestThemeColorsComplete(t *testing.T) {
	for _, base := range themeBaseChoices {
		for _, palette := range paletteChoices {
			id := themeID(base, palette)
			checkThemeColors(t, resolveTheme(id))
			checkThemeColors(t, resolveThemeFor(id, true))
		}
	}
	oled := resolveTheme(themeID("oled", "blue"))
	for _, key := range []string{"bg", "surface", "sidebar"} {
		if oled.Colors[key] != "#000000" {
			t.Errorf("OLED %s = %q, want #000000", key, oled.Colors[key])
		}
	}
}

func TestExtraThemes(t *testing.T) {
	if len(extraThemes) != 22 {
		t.Fatalf("extraThemes = %d, want 22 illustrated themes", len(extraThemes))
	}
	wantIDs := []string{
		"extra-matrix", "extra-evangelion", "extra-berserk",
		"extra-naruto", "extra-onepiece", "extra-cyberpunk",
		"extra-vaporwave", "extra-dragonball", "extra-zelda",
		"extra-darksouls", "extra-metalgear", "extra-callofduty",
		"extra-assassinscreed", "extra-usa", "extra-cuba",
		"extra-comunismo", "extra-dexter", "extra-money",
		"extra-gta6", "extra-japon", "extra-espana", "extra-toxic",
	}
	seen := make(map[string]bool)
	motifs := make(map[string]bool)
	backgrounds := make(map[string]bool)
	for _, ex := range extraThemes {
		if ex.ID == "" || seen[ex.ID] {
			t.Errorf("duplicate or empty extra id %q", ex.ID)
		}
		seen[ex.ID] = true
		if ex.ID == "extra-terminal" {
			t.Error("removed Terminal theme is still in the catalog")
		}
		if ex.Motif == "" || motifs[ex.Motif] {
			t.Errorf("extra %q has empty or duplicate motif %q", ex.ID, ex.Motif)
		}
		motifs[ex.Motif] = true
		if _, ok := catalog[ex.NameKey]; !ok {
			t.Errorf("missing label %q for extra %q", ex.NameKey, ex.ID)
		}
		if pair := catalog[ex.NameKey]; pair[0] == "" || pair[1] == "" {
			t.Errorf("empty label %q for extra %q", ex.NameKey, ex.ID)
		}
		if ex.Background == "" || backgrounds[ex.Background] {
			t.Errorf("extra %q has empty or duplicate background %q", ex.ID, ex.Background)
		}
		backgrounds[ex.Background] = true
		data := backgroundImage(ex.Background)
		if len(data) == 0 {
			t.Errorf("extra %q background %q is not embedded", ex.ID, ex.Background)
		} else if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err != nil {
			t.Errorf("extra %q background %q is not a JPEG: %v", ex.ID, ex.Background, err)
		} else if cfg.Width != 1280 || cfg.Height != 800 {
			t.Errorf("extra %q background = %dx%d, want 1280x800", ex.ID, cfg.Width, cfg.Height)
		}
		spec := resolveThemeFor(ex.ID, false)
		if !spec.Extra || spec.ID != ex.ID || spec.Base != "extra" || spec.Motif != ex.Motif ||
			spec.Background != ex.Background || spec.Dark != ex.Dark {
			t.Errorf("extra %q resolves to %+v", ex.ID, spec)
		}
		if got := normalizeThemeID(ex.ID); got != ex.ID {
			t.Errorf("normalizeThemeID(%q) = %q", ex.ID, got)
		}
		if got := extraThemeIDForMotif(ex.Motif); got != ex.ID {
			t.Errorf("extraThemeIDForMotif(%q) = %q, want %q", ex.Motif, got, ex.ID)
		}
		checkThemeColors(t, spec)
		colors := donutPalette(spec)
		if len(colors) != maxProcessSlices+1 {
			t.Errorf("donutPalette(%q) has %d colours, want %d", ex.ID, len(colors), maxProcessSlices+1)
		}
	}
	for _, id := range wantIDs {
		if !seen[id] {
			t.Errorf("missing required extra theme %q", id)
		}
	}
	if isExtraThemeID("extra-missing") {
		t.Error("unknown extra id reported as extra")
	}
}

// TestBackgroundImage checks that only valid embedded JPEG assets resolve and
// malformed or traversal paths are rejected.
func TestBackgroundImage(t *testing.T) {
	for _, path := range []string{
		"", "assets/backgrounds/missing.jpg", "assets/backgrounds/../x.jpg",
		"assets/backgrounds/x.png", "other/matrix.jpg",
	} {
		if got := backgroundImage(path); got != nil {
			t.Errorf("backgroundImage(%q) = %d bytes, want nil", path, len(got))
		}
	}
	if data := backgroundImage("assets/backgrounds/matrix.jpg"); len(data) < 1000 {
		t.Errorf("matrix background = %d bytes, want embedded JPEG", len(data))
	}
}

func TestThemeMigration(t *testing.T) {
	if got := resolveTheme("does-not-exist").ID; got != defaultThemeID {
		t.Errorf("unknown theme = %q, want %q", got, defaultThemeID)
	}
	for old, want := range map[string]string{
		"auto": "auto-blue", "light": "light-blue", "dark": "dark-blue",
		"oled": "oled-gray", "matrix": "dark-green", "oled-matrix": "dark-green",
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
	for _, base := range themeBaseChoices {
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
	if !themeIsAuto("auto-blue") || !themeIsAuto("auto-green") || themeIsAuto("light-blue") ||
		themeIsAuto("extra-matrix") {
		t.Error("themeIsAuto mismatch")
	}
}

func TestDonutPalette(t *testing.T) {
	for _, base := range themeBaseChoices {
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
	for _, spec := range []themeSpec{
		resolveTheme(defaultThemeID),
		resolveTheme("extra-matrix"),
	} {
		css := stylesheet(spec)
		for _, rule := range []string{
			"transition-property:", "transition-duration:", ":active", ".social-link",
			".social-link:hover", ".social-link:active", "link.social-link",
			"text-decoration-line: none", ".extra-theme", "alpha(",
			".avatar", ".avatar-button", ".chart-card", ".metric-tile", ".selected",
			".palette-option.selected", ".theme-choice.selected", ".process-row-highlight",
			".legend-hover", ".unlock-badge", ".feature-row", ".compact .card",
			".reduce-motion",
		} {
			if !strings.Contains(css, rule) {
				t.Errorf("stylesheet(%q) missing %q", spec.ID, rule)
			}
		}
		if strings.Contains(css, "button.social-link") {
			t.Errorf("stylesheet(%q) targets button.social-link, but GtkLinkButton is a link node", spec.ID)
		}
		if strings.Contains(css, ".theme-dot") {
			t.Errorf("stylesheet still contains the old CSS theme dots")
		}
	}
}
