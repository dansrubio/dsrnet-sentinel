// modules/app/style.go
// The stylesheet of the native GUI: light/dark bases with selectable colour palettes.
// Used by window.go and sections.go; depends only on the standard library.
package main

import "strings"

// themeSpec is one resolved appearance: its identifier, base, palette, whether
// it uses the dark GTK preference, and the colours referenced as @name in CSS.
type themeSpec struct {
	ID      string
	Base    string
	Palette string
	Dark    bool
	Colors  map[string]string
}

var themeKeys = [...]string{
	"bg", "surface", "sidebar", "border", "text", "muted",
	"accent", "on_accent", "hover", "good", "danger", "warn",
	"rx", "tx",
}

// themeBases are the two explicit base appearances, in display order.
var themeBases = []string{"light", "dark"}

// paletteChoices are the accent colour combinations, in display order.
var paletteChoices = []string{
	"blue", "teal", "green", "purple", "pink",
	"red", "orange", "yellow", "gray",
}

const (
	defaultThemeBase    = "light"
	defaultThemePalette = "blue"
	defaultThemeID      = "light-blue"
)

// basePalette holds the neutral surface colours of each base theme.
type basePalette struct {
	colors map[string]string
}

var basePalettes = map[string]basePalette{
	"light": {map[string]string{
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
	"dark": {map[string]string{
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
	"green": {
		light: colorPair{"#15803d", "#ffffff"}, dark: colorPair{"#4ade80", "#052e16"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"purple": {
		light: colorPair{"#7c3aed", "#ffffff"}, dark: colorPair{"#a78bfa", "#1b1236"},
		txLight: "#d97706", txDark: "#f5a524",
	},
	"pink": {
		light: colorPair{"#db2777", "#ffffff"}, dark: colorPair{"#f472b6", "#3b0a24"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"red": {
		light: colorPair{"#dc2626", "#ffffff"}, dark: colorPair{"#f87171", "#360909"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"orange": {
		light: colorPair{"#c2410c", "#ffffff"}, dark: colorPair{"#fb923c", "#331006"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"yellow": {
		light: colorPair{"#a16207", "#ffffff"}, dark: colorPair{"#facc15", "#231a00"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
	"gray": {
		light: colorPair{"#475569", "#ffffff"}, dark: colorPair{"#cbd5e1", "#111827"},
		txLight: "#0e7490", txDark: "#38bdf8",
	},
}

// legacyThemes migrates theme identifiers saved by the previous 40-theme
// catalog to the closest base and colour combination.
var legacyThemes = map[string]string{
	"auto":        defaultThemeID,
	"light":       "light-blue",
	"dark":        "dark-blue",
	"oled":        "dark-gray",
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
	if _, exists := basePalettes[base]; !exists {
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
	if _, _, ok := splitThemeID(id); ok {
		return id
	}
	if mapped, ok := legacyThemes[id]; ok {
		return mapped
	}
	return defaultThemeID
}

// resolveTheme returns the palette for id. Unknown ids fall back to the
// default light theme.
func resolveTheme(id string) themeSpec {
	base, palette, ok := splitThemeID(normalizeThemeID(id))
	if !ok {
		base, palette = defaultThemeBase, defaultThemePalette
	}
	baseColors := basePalettes[base].colors
	spec, _ := palettes[palette]
	pair := spec.light
	tx := spec.txLight
	if base == "dark" {
		pair = spec.dark
		tx = spec.txDark
	}
	colors := make(map[string]string, len(themeKeys))
	for key, value := range baseColors {
		colors[key] = value
	}
	colors["accent"] = pair.accent
	colors["on_accent"] = pair.on
	colors["rx"] = pair.accent
	colors["tx"] = tx
	return themeSpec{
		ID:      themeID(base, palette),
		Base:    base,
		Palette: palette,
		Dark:    base == "dark",
		Colors:  colors,
	}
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
.nav-item.selected { background: @accent; color: @on_accent; font-weight: bold; }
.page-title { font-size: 26px; font-weight: bold; letter-spacing: -0.3px; }
.title-big { font-size: 26px; font-weight: bold; }
.section-title { font-size: 16px; font-weight: bold; margin-top: 10px; }
.card { background: @surface; border: 1px solid @border; border-radius: 14px; padding: 18px; }
.chart-card { padding: 20px; }
.error-card { border-color: @danger; }
.stat-card { padding: 14px 16px; }
.toolbar { padding: 8px 10px; background: @surface; border: 1px solid @border; border-radius: 12px; }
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
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link) { background: @surface; color: @text; border: 1px solid @border; box-shadow: none; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):hover { background: @hover; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):active { background: @accent; color: @on_accent; border-color: @accent; }
button.copy-chip { background: @hover; color: @text; border: 1px solid @border; border-radius: 999px; padding: 3px 11px; box-shadow: none; font-weight: bold; }
button.copy-chip:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.copy-chip:active { background: @accent; color: @on_accent; }
.linked button.selected:not(.nav-item), .linked button.selected:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.link { color: @accent; padding-left: 0; }
button.social-link { background: @hover; color: @text; border: 1px solid @border; border-radius: 10px; padding: 8px 14px; box-shadow: none; }
button.social-link:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.social-link:active { background: @accent; color: @on_accent; }
.avatar { border-radius: 18px; border: 1px solid @border; background: @bg; padding: 4px; }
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
