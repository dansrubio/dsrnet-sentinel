// modules/app/style.go
// The stylesheet of the native GUI: five brightness bases, automatic system mode,
// selectable colour palettes and unlockable extra themes.
// Used by window.go and sections.go; depends only on the standard library and extra_themes.go.
package main

import "strings"

// themeSpec is one resolved appearance: its identifier, base, palette, whether
// it uses the dark GTK preference, whether it is an unlockable extra theme, its
// optional motif wallpaper and the colours referenced as @name in CSS.
type themeSpec struct {
	ID      string
	Base    string
	Palette string
	Dark    bool
	Extra   bool
	Motif   string
	Colors  map[string]string
}

var themeKeys = [...]string{
	"bg", "surface", "sidebar", "border", "text", "muted",
	"accent", "on_accent", "hover", "good", "danger", "warn",
	"rx", "tx",
}

// themeBases are the explicit bases ordered from lightest to darkest.
var themeBases = []string{"light", "sepia", "gray", "dark", "oled"}

// themeBaseChoices includes the automatic system-following option first.
var themeBaseChoices = []string{"auto", "light", "sepia", "gray", "dark", "oled"}

// paletteChoices are the accent colour combinations, in display order.
var paletteChoices = []string{
	"blue", "teal", "cyan", "green", "lime", "yellow", "orange", "coral",
	"red", "rose", "pink", "magenta", "purple", "violet", "indigo", "gray", "brown",
}

const (
	defaultThemeBase    = "light"
	defaultThemePalette = "blue"
	defaultThemeID      = "light-blue"
)

// basePalette holds the neutral surface colours of each base theme and
// whether it uses the dark colour variant.
type basePalette struct {
	dark   bool
	colors map[string]string
}

var basePalettes = map[string]basePalette{
	"light": {false, map[string]string{
		"bg":      "#f5f7fb",
		"surface": "#ffffff",
		"sidebar": "#eef2f8",
		"border":  "#d9e0ea",
		"text":    "#172031",
		"muted":   "#5b6779",
		"hover":   "#e5ebf4",
		"good":    "#16805a",
		"danger":  "#c62828",
		"warn":    "#b45309",
	}},
	"sepia": {false, map[string]string{
		"bg":      "#f6eedb",
		"surface": "#fffaf0",
		"sidebar": "#efe4cb",
		"border":  "#d8c8a7",
		"text":    "#3f3423",
		"muted":   "#7a6a51",
		"hover":   "#e9dcc0",
		"good":    "#2f7d52",
		"danger":  "#b23a2f",
		"warn":    "#a15c12",
	}},
	"gray": {false, map[string]string{
		"bg":      "#e6e7ea",
		"surface": "#f7f8fa",
		"sidebar": "#dadce1",
		"border":  "#c3c7cf",
		"text":    "#1f2329",
		"muted":   "#5b626e",
		"hover":   "#d6d9e0",
		"good":    "#237a57",
		"danger":  "#b83232",
		"warn":    "#9a5b10",
	}},
	"dark": {true, map[string]string{
		"bg":      "#0f141b",
		"surface": "#181f2a",
		"sidebar": "#131922",
		"border":  "#2a3442",
		"text":    "#e7ecf4",
		"muted":   "#98a5b8",
		"hover":   "#222c3a",
		"good":    "#6fd39a",
		"danger":  "#f28b82",
		"warn":    "#f5b85c",
	}},
	"oled": {true, map[string]string{
		"bg":      "#000000",
		"surface": "#000000",
		"sidebar": "#000000",
		"border":  "#202020",
		"text":    "#f5f5f5",
		"muted":   "#9a9a9a",
		"hover":   "#161616",
		"good":    "#6ee7a0",
		"danger":  "#ff7b72",
		"warn":    "#fbbf24",
	}},
}

// colorPair is the accent colour and the text colour drawn on top of it.
type colorPair struct {
	accent string
	on     string
}

// paletteSpec defines one colour combination for the light and dark bases.
// tx is the second chart series of the matching base.
type paletteSpec struct {
	light   colorPair
	dark    colorPair
	txLight string
	txDark  string
}

var palettes = map[string]paletteSpec{
	"blue": {
		light: colorPair{"#2563eb", "#ffffff"}, dark: colorPair{"#6aa2ff", "#08101f"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"teal": {
		light: colorPair{"#0f766e", "#ffffff"}, dark: colorPair{"#2dd4bf", "#03201c"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"cyan": {
		light: colorPair{"#0e7490", "#ffffff"}, dark: colorPair{"#22d3ee", "#06222b"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"green": {
		light: colorPair{"#15803d", "#ffffff"}, dark: colorPair{"#4ade80", "#052e16"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"lime": {
		light: colorPair{"#4d7c0f", "#ffffff"}, dark: colorPair{"#a3e635", "#1a2604"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"yellow": {
		light: colorPair{"#a16207", "#ffffff"}, dark: colorPair{"#facc15", "#231a00"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"orange": {
		light: colorPair{"#c2410c", "#ffffff"}, dark: colorPair{"#fb923c", "#331006"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"coral": {
		light: colorPair{"#be4b49", "#ffffff"}, dark: colorPair{"#ff8a80", "#2d0b0a"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"red": {
		light: colorPair{"#dc2626", "#ffffff"}, dark: colorPair{"#f87171", "#360909"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"rose": {
		light: colorPair{"#be123c", "#ffffff"}, dark: colorPair{"#fb7185", "#340a16"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"pink": {
		light: colorPair{"#db2777", "#ffffff"}, dark: colorPair{"#f472b6", "#3b0a24"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"magenta": {
		light: colorPair{"#a21caf", "#ffffff"}, dark: colorPair{"#e879f9", "#2f0738"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"purple": {
		light: colorPair{"#7c3aed", "#ffffff"}, dark: colorPair{"#a78bfa", "#1b1236"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"violet": {
		light: colorPair{"#6d28d9", "#ffffff"}, dark: colorPair{"#c4b5fd", "#1e163f"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"indigo": {
		light: colorPair{"#4338ca", "#ffffff"}, dark: colorPair{"#818cf8", "#11143f"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"gray": {
		light: colorPair{"#475569", "#ffffff"}, dark: colorPair{"#cbd5e1", "#111827"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"brown": {
		light: colorPair{"#7c4a21", "#ffffff"}, dark: colorPair{"#c8956a", "#2b1808"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
}

// legacyThemes migrates theme identifiers saved by the previous 40-theme
// catalog to the closest base and colour combination.
var legacyThemes = map[string]string{
	"auto":        "auto-blue",
	"light":       "light-blue",
	"dark":        "dark-blue",
	"oled":        "oled-gray",
	"matrix":      "dark-green",
	"summer":      "light-orange",
	"winter":      "light-teal",
	"pinky":       "light-pink",
	"cyberpunk":   "dark-pink",
	"dracula":     "dark-purple",
	"nord":        "dark-teal",
	"tokyo-night": "dark-purple",
	"sunset":      "dark-orange",
	"sunrise":     "light-orange",
	"forest":      "dark-green",
	"ocean":       "dark-teal",
	"lavender":    "light-purple",
	"rose-gold":   "light-pink",
	"cherry":      "light-red",
	"coffee":      "light-orange",
	"mocha":       "dark-orange",
	"mint":        "light-green",
	"peach":       "light-orange",
	"sakura":      "light-pink",
	"amber":       "dark-yellow",
	"neon":        "dark-green",
	"ghost":       "light-gray",
	"carbon":      "dark-gray",
	"arctic":      "light-teal",
	"blood":       "dark-red",
	"royal":       "dark-yellow",
	"galaxy":      "dark-purple",
	"aurora":      "dark-teal",
	"desert":      "light-orange",
	"tropical":    "light-teal",
	"candy":       "light-pink",
	"plasma":      "dark-pink",
	"slate":       "dark-gray",
	"lemon":       "light-yellow",
	"midnight":    "dark-blue",
	"ruby":        "dark-red",
	"sapphire":    "dark-blue",
	"peacock":     "dark-teal",
	"oled-matrix": "dark-green",
}

// themeID builds the identifier of a base and palette pair.
func themeID(base, palette string) string { return base + "-" + palette }

// splitThemeID splits a canonical identifier; ok is false for anything else.
func splitThemeID(id string) (base, palette string, ok bool) {
	base, palette, found := strings.Cut(id, "-")
	if !found {
		return "", "", false
	}
	if _, exists := basePalettes[base]; !exists && base != "auto" {
		return "", "", false
	}
	if _, exists := palettes[palette]; !exists {
		return "", "", false
	}
	return base, palette, true
}

// normalizeThemeID returns a canonical identifier, migrating legacy names and
// falling back to the default for unknown values.
func normalizeThemeID(id string) string {
	if isExtraThemeID(id) {
		return id
	}
	if _, _, ok := splitThemeID(id); ok {
		return id
	}
	if mapped, ok := legacyThemes[id]; ok {
		return mapped
	}
	return defaultThemeID
}

// resolveTheme returns the palette for id using the light variant for the
// automatic base. Unknown ids fall back to the default light theme.
func resolveTheme(id string) themeSpec {
	return resolveThemeFor(id, false)
}

// resolveThemeFor resolves id, choosing the automatic base according to
// systemDark. Extra themes return their own complete colour set and motif.
func resolveThemeFor(id string, systemDark bool) themeSpec {
	id = normalizeThemeID(id)
	if ex, ok := extraThemeByID(id); ok {
		return themeSpec{
			ID:     id,
			Base:   "extra",
			Dark:   ex.Dark,
			Extra:  true,
			Motif:  ex.Motif,
			Colors: cloneColors(ex.Colors),
		}
	}
	base, palette, ok := splitThemeID(id)
	if !ok {
		base, palette = defaultThemeBase, defaultThemePalette
	}
	effective := base
	if effective == "auto" {
		if systemDark {
			effective = "dark"
		} else {
			effective = "light"
		}
	}
	baseSpec, ok := basePalettes[effective]
	if !ok {
		effective = defaultThemeBase
		baseSpec = basePalettes[effective]
	}
	spec, ok := palettes[palette]
	if !ok {
		palette = defaultThemePalette
		spec = palettes[palette]
	}
	pair := spec.light
	tx := spec.txLight
	if baseSpec.dark {
		pair = spec.dark
		tx = spec.txDark
	}
	colors := cloneColors(baseSpec.colors)
	colors["accent"] = pair.accent
	colors["on_accent"] = pair.on
	colors["rx"] = pair.accent
	colors["tx"] = tx
	return themeSpec{
		ID:      themeID(base, palette),
		Base:    base,
		Palette: palette,
		Dark:    baseSpec.dark,
		Colors:  colors,
	}
}

// cloneColors copies a theme colour map.
func cloneColors(in map[string]string) map[string]string {
	out := make(map[string]string, len(themeKeys))
	for _, key := range themeKeys {
		out[key] = in[key]
	}
	return out
}

// baseIsDark reports whether a base uses the dark palette variant. The
// automatic base follows systemDark.
func baseIsDark(base string, systemDark bool) bool {
	if base == "auto" {
		return systemDark
	}
	return basePalettes[base].dark
}

// themeIsAuto reports whether an identifier uses the automatic system base.
func themeIsAuto(id string) bool {
	base, _, ok := splitThemeID(normalizeThemeID(id))
	return ok && base == "auto"
}

// paletteAccent returns the accent colour a palette uses on a base.
func paletteAccent(palette string, dark bool) string {
	spec, ok := palettes[palette]
	if !ok {
		spec = palettes[defaultThemePalette]
	}
	if dark {
		return spec.dark.accent
	}
	return spec.light.accent
}

const cssRules = `
window { background: @bg; color: @text; }
headerbar { background: @surface; color: @text; border-bottom: 1px solid @border; box-shadow: none; padding: 6px 10px; }
.sidebar { background: @sidebar; border-right: 1px solid @border; padding: 10px 8px; }
.nav-group { color: @muted; font-size: 75%; font-weight: bold; letter-spacing: 1px; margin: 14px 10px 4px 10px; }
.nav-item { background: transparent; color: @text; border: none; box-shadow: none; border-radius: 9px; padding: 8px 10px; }
.nav-item:hover { background: @hover; }
.nav-item:active { background: @accent; color: @on_accent; }
.nav-item.selected, .nav-item.selected:hover { background: @accent; color: @on_accent; }
.nav-item.page-title { font-size: 26px; font-weight: bold; letter-spacing: -0.3px; }
.title-big { font-size: 26px; font-weight: bold; }
.section-title { font-size: 16px; font-weight: bold; margin-top: 10px; }
.card { background: @surface; border: 1px solid @border; border-radius: 14px; padding: 18px; }
.chart-card { padding: 20px; }
.error-card { border-color: @danger; }
.stat-card { padding: 14px 16px; }
.toolbar { padding: 8px 10px; background: @surface; border: 1px solid @border; border-radius: 12px; }
.palette-option, .theme-choice { background: @surface; color: @text; border: 1px solid @border; border-radius: 10px; padding: 7px 12px; box-shadow: none; }
.palette-option:hover, .theme-choice:hover { background: @hover; }
.palette-option.selected, .palette-option.selected:hover,
.theme-choice.selected, .theme-choice.selected:hover { background: @accent; color: @on_accent; border-color: @accent; font-weight: bold; }
.process-row-highlight { background: @hover; border-color: @accent; box-shadow: inset 3px 0 0 @accent; }
.legend-hover { background: @hover; border-radius: 8px; padding: 2px 6px; }
.avatar { background: @surface; border: 2px solid @border; border-radius: 22px; padding: 0; box-shadow: none; }
.avatar:hover { border-color: @accent; }
.avatar-button { border: none; padding: 0; background: transparent; box-shadow: none; }
.avatar-button:hover, .avatar-button:active { background: transparent; }
.social-row { background: transparent; }
button.social-link { background: @hover; color: @text; border: 1px solid @border; border-radius: 12px; padding: 11px 14px; box-shadow: none; }
.social-name { font-weight: bold; }
.social-handle { font-size: 85%; color: @muted; }
button.social-link:hover .social-handle, button.social-link:active .social-handle { color: @on_accent; }
.extra-banner { padding: 0; overflow: hidden; border-radius: 14px; }
.unlock-badge { background: @accent; color: @on_accent; border-radius: 99px; padding: 3px 10px; font-size: 85%; font-weight: bold; }
.feature-row { background: @bg; border: 1px solid @border; border-radius: 10px; padding: 10px 12px; }
.compact .card { padding: 12px; }
.compact .chart-card { padding: 14px; }
.compact .metric-tile { padding: 10px; }
.compact .page-title { font-size: 22px; }
.compact .stat-value, .compact .metric-value { font-size: 21px; }
.reduce-motion, .reduce-motion button, .reduce-motion .nav-item,
.reduce-motion .ip-chip, .reduce-motion .copy-chip, .reduce-motion .social-link {
  transition-duration: 0ms;
}
.stat-icon { color: @muted; }
.card-title { font-size: 105%; font-weight: bold; }
.result-text { background: @bg; border: 1px solid @border; border-radius: 10px; padding: 12px; font-family: monospace; }
.input-label { font-size: 85%; color: @muted; }
.row-title { font-weight: bold; }
.stat-value { font-size: 25px; font-weight: bold; }
.metric-tile { background: @bg; border: 1px solid @border; border-radius: 12px; padding: 16px; }
.metric-value { font-size: 26px; font-weight: bold; }
.ip-card { background: @bg; border: 1px solid @border; border-radius: 12px; padding: 14px; }
.ip-chip { background: @surface; color: @text; border: 1px solid @border; border-radius: 10px; padding: 9px 12px; box-shadow: none; }
.ip-chip:hover { background: @accent; color: @on_accent; border-color: @accent; }
.ip-chip:active { background: @hover; }
.dim { color: @muted; }
.ok { color: @good; }
.bad { color: @danger; }
.rx { color: @rx; font-weight: bold; }
.tx { color: @tx; font-weight: bold; }
.accent { color: @accent; font-weight: bold; }
.badge { background: @hover; color: @muted; border-radius: 99px; padding: 2px 10px; font-size: 85%; }
.sev-info { border-left: 4px solid @accent; }
.sev-warning { border-left: 4px solid @warn; }
.sev-error, .sev-critical { border-left: 4px solid @danger; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):not(.palette-option):not(.theme-choice):not(.avatar-button) { background: @surface; color: @text; border: 1px solid @border; box-shadow: none; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):not(.palette-option):not(.theme-choice):not(.avatar-button):hover { background: @hover; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):not(.palette-option):not(.theme-choice):not(.avatar-button):active { background: @accent; color: @on_accent; border-color: @accent; }
button.copy-chip { background: @hover; color: @text; border: 1px solid @border; border-radius: 999px; padding: 3px 11px; box-shadow: none; font-weight: bold; }
button.copy-chip:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.copy-chip:active { background: @accent; color: @on_accent; }
.linked button.selected:not(.nav-item), .linked button.selected:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.link { color: @accent; padding-left: 0; }
button.social-link:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.social-link:active { background: @accent; color: @on_accent; }
.avatar-placeholder { font-size: 230%; font-weight: bold; color: @muted; padding: 34px 42px; }
button, .nav-item, .ip-chip, .copy-chip, button.social-link {
  transition-property: background-color, color, border-color, box-shadow;
  transition-duration: 140ms;
  transition-timing-function: ease;
}
`

// stylesheet builds the CSS of the resolved theme.
func stylesheet(theme themeSpec) string {
	var out strings.Builder
	for _, key := range themeKeys {
		out.WriteString("@define-color " + key + " " + theme.Colors[key] + ";\n")
	}
	out.WriteString(cssRules)
	return out.String()
}

// chartPalette returns the first-series, second-series and grid colours for
// the line charts of the resolved theme.
func chartPalette(theme themeSpec) (first, second, grid string) {
	p := theme.Colors
	return p["rx"], p["tx"], p["border"]
}

// donutPalette returns the distinct slice colours of the circular charts: the
// theme accent first and a readable set of related hues for the remaining
// slices. The last colour is the neutral bucket for grouped processes.
func donutPalette(theme themeSpec) []string {
	if theme.Dark {
		return []string{
			theme.Colors["accent"], "#38bdf8", "#2dd4bf", "#4ade80", "#facc15",
			"#fb923c", "#f87171", "#f472b6", "#94a3b8",
		}
	}
	return []string{
		theme.Colors["accent"], "#0284c7", "#0d9488", "#16a34a", "#ca8a04",
		"#ea580c", "#dc2626", "#db2777", "#64748b",
	}
}
