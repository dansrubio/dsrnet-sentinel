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
	ID         string
	Base       string
	Palette    string
	Dark       bool
	Extra      bool
	Motif      string
	Background string
	Colors     map[string]string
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
		"bg":      "#eef2f8",
		"surface": "#ffffff",
		"sidebar": "#e3e9f3",
		"border":  "#b9c6da",
		"text":    "#0f172a",
		"muted":   "#4b5b73",
		"hover":   "#d9e3f1",
		"good":    "#0a8f5a",
		"danger":  "#d11f2f",
		"warn":    "#c25700",
	}},
	"sepia": {false, map[string]string{
		"bg":      "#f4e6c8",
		"surface": "#fff8e8",
		"sidebar": "#e9d7af",
		"border":  "#c9b184",
		"text":    "#352812",
		"muted":   "#6b5838",
		"hover":   "#e2cd9f",
		"good":    "#1f8a50",
		"danger":  "#c02828",
		"warn":    "#b45309",
	}},
	"gray": {false, map[string]string{
		"bg":      "#dfe3e9",
		"surface": "#f7f9fc",
		"sidebar": "#cfd5df",
		"border":  "#aab3c0",
		"text":    "#111827",
		"muted":   "#4b5563",
		"hover":   "#cbd2dd",
		"good":    "#107a52",
		"danger":  "#c62828",
		"warn":    "#a65300",
	}},
	"dark": {true, map[string]string{
		"bg":      "#0a1018",
		"surface": "#131d2b",
		"sidebar": "#0e1622",
		"border":  "#31445c",
		"text":    "#f0f5ff",
		"muted":   "#a6b6cc",
		"hover":   "#1e2d42",
		"good":    "#5cf29b",
		"danger":  "#ff6b6b",
		"warn":    "#ffc24d",
	}},
	"oled": {true, map[string]string{
		"bg":      "#000000",
		"surface": "#000000",
		"sidebar": "#000000",
		"border":  "#2b2b2b",
		"text":    "#ffffff",
		"muted":   "#b3b3b3",
		"hover":   "#1f1f1f",
		"good":    "#5cff9e",
		"danger":  "#ff6b6b",
		"warn":    "#ffd23f",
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
		light: colorPair{"#1d4ed8", "#ffffff"}, dark: colorPair{"#5aa2ff", "#061024"},
		txLight: "#d97706", txDark: "#ffb84d",
	},
	"teal": {
		light: colorPair{"#0b8a80", "#ffffff"}, dark: colorPair{"#14e6cc", "#032420"},
		txLight: "#d97706", txDark: "#ffb84d",
	},
	"cyan": {
		light: colorPair{"#0891b2", "#ffffff"}, dark: colorPair{"#22e3ff", "#04222b"},
		txLight: "#d97706", txDark: "#ffb84d",
	},
	"green": {
		light: colorPair{"#128a3f", "#ffffff"}, dark: colorPair{"#39ff88", "#032b12"},
		txLight: "#d97706", txDark: "#ffb84d",
	},
	"lime": {
		light: colorPair{"#3f7d0a", "#ffffff"}, dark: colorPair{"#b6ff3b", "#162604"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"yellow": {
		light: colorPair{"#b45309", "#ffffff"}, dark: colorPair{"#ffe100", "#241a00"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"orange": {
		light: colorPair{"#d14900", "#ffffff"}, dark: colorPair{"#ff9a3d", "#2e1002"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"coral": {
		light: colorPair{"#d14343", "#ffffff"}, dark: colorPair{"#ff8a80", "#2d0b0a"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"red": {
		light: colorPair{"#e11d2e", "#ffffff"}, dark: colorPair{"#ff5c5c", "#380909"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"rose": {
		light: colorPair{"#e11d48", "#ffffff"}, dark: colorPair{"#ff5c8a", "#380a1b"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"pink": {
		light: colorPair{"#e0218a", "#ffffff"}, dark: colorPair{"#ff6ec7", "#3b0826"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"magenta": {
		light: colorPair{"#b51cc9", "#ffffff"}, dark: colorPair{"#f06bff", "#30073a"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"purple": {
		light: colorPair{"#7c3aed", "#ffffff"}, dark: colorPair{"#b18cff", "#1b1236"},
		txLight: "#d97706", txDark: "#ffb84d",
	},
	"violet": {
		light: colorPair{"#6d28d9", "#ffffff"}, dark: colorPair{"#c4a1ff", "#1e163f"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"indigo": {
		light: colorPair{"#4338ca", "#ffffff"}, dark: colorPair{"#8b9cff", "#11143f"},
		txLight: "#d97706", txDark: "#ffb84d",
	},
	"gray": {
		light: colorPair{"#475569", "#ffffff"}, dark: colorPair{"#cbd5e1", "#111827"},
		txLight: "#0e7490", txDark: "#38d9ff",
	},
	"brown": {
		light: colorPair{"#8a4b16", "#ffffff"}, dark: colorPair{"#d89a66", "#2b1808"},
		txLight: "#0e7490", txDark: "#38d9ff",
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
			ID:         id,
			Base:       "extra",
			Dark:       ex.Dark,
			Extra:      true,
			Motif:      ex.Motif,
			Background: ex.Background,
			Colors:     cloneColors(ex.Colors),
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
.nav-group { color: @accent; font-size: 75%; font-weight: bold; letter-spacing: 1.2px; margin: 14px 10px 4px 10px; }
.nav-item { background: transparent; color: @text; border: none; box-shadow: none; border-radius: 9px; padding: 8px 10px; border-left: 3px solid transparent; }
.nav-item:hover { background: @hover; border-left-color: @accent; }
.nav-item:active { background: @accent; color: @on_accent; }
.nav-item.selected, .nav-item.selected:hover { background: @accent; color: @on_accent; border-left-color: @on_accent; }
.nav-item.page-title { font-size: 26px; font-weight: bold; letter-spacing: -0.3px; }
.page-title { color: @accent; font-size: 26px; font-weight: bold; letter-spacing: -0.3px; }
.title-big { font-size: 26px; font-weight: bold; }
.section-title { color: @accent; font-size: 16px; font-weight: bold; margin-top: 10px; }
.card { background: @surface; border: 1px solid @border; border-top: 2px solid @accent; border-radius: 14px; padding: 18px; }
.chart-card { padding: 20px; }
.error-card { border-color: @danger; border-top-color: @danger; }
.stat-card { padding: 14px 16px; }
.toolbar { padding: 8px 10px; background: @surface; border: 1px solid @border; border-top: 2px solid @accent; border-radius: 12px; }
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
.social-link, link.social-link { background: @hover; color: @text; border: 1px solid @border; border-radius: 12px; padding: 11px 14px; box-shadow: none; text-decoration-line: none; }
.social-card { padding: 10px 12px; }
.social-repo { padding: 8px 14px; }
.social-link:hover, link.social-link:hover { background: @accent; color: @on_accent; border-color: @accent; }
.social-link:active, link.social-link:active { background: @accent; color: @on_accent; border-color: @on_accent; }
.social-name { font-weight: bold; }
.social-handle { font-size: 85%; color: @muted; }
.social-link .social-name, .social-link .social-handle { text-decoration-line: none; }
.social-link:hover .social-handle, .social-link:active .social-handle,
link.social-link:hover .social-handle, link.social-link:active .social-handle { color: @on_accent; }
.extra-banner { padding: 0; border-radius: 14px; }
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
.card-title { color: @accent; font-size: 105%; font-weight: bold; }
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
.badge { background: alpha(@accent, 0.18); color: @accent; border-radius: 99px; padding: 2px 10px; font-size: 85%; }
.sev-info { border-left: 4px solid @accent; }
.sev-warning { border-left: 4px solid @warn; }
.sev-error, .sev-critical { border-left: 4px solid @danger; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):not(.palette-option):not(.theme-choice):not(.avatar-button):not(.palette-row) { background: @surface; color: @text; border: 1px solid @border; box-shadow: none; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):not(.palette-option):not(.theme-choice):not(.avatar-button):not(.palette-row):hover { background: @hover; }
button:not(.nav-item):not(.link):not(.copy-chip):not(.ip-chip):not(.social-link):not(.palette-option):not(.theme-choice):not(.avatar-button):not(.palette-row):active { background: @accent; color: @on_accent; border-color: @accent; }
button.chart-export { padding: 4px 12px; }
.profile-item { background: transparent; }
button.profile-delete { padding: 4px 10px; }
.palette-backdrop { background: alpha(black, 0.45); }
.palette-panel { background: @surface; border: 1px solid @accent; border-radius: 16px; padding: 18px; box-shadow: 0 12px 34px alpha(black, 0.38); }
.palette-title { color: @accent; font-size: 125%; font-weight: bold; }
button.palette-row { background: @surface; color: @text; border: 1px solid @border; border-radius: 10px; padding: 8px 12px; box-shadow: none; }
button.palette-row:hover { background: @hover; }
button.palette-row.selected, button.palette-row.selected:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.palette-row.selected label { color: @on_accent; }
button.copy-chip { background: @hover; color: @text; border: 1px solid @border; border-radius: 999px; padding: 3px 11px; box-shadow: none; font-weight: bold; }
button.copy-chip:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.copy-chip:active { background: @accent; color: @on_accent; }
.linked button.selected:not(.nav-item), .linked button.selected:hover { background: @accent; color: @on_accent; border-color: @accent; }
button.link { color: @accent; padding-left: 0; }
.avatar-placeholder { font-size: 230%; font-weight: bold; color: @muted; padding: 34px 42px; }
button, .nav-item, .ip-chip, .copy-chip, .social-link {
  transition-property: background-color, color, border-color, box-shadow;
  transition-duration: 140ms;
  transition-timing-function: ease;
}
window.extra-theme { background: @bg; }
.extra-theme headerbar { background: alpha(@surface, 0.82); border-bottom-color: alpha(@accent, 0.65); }
.extra-theme .sidebar { background: alpha(@sidebar, 0.78); border-right-color: alpha(@accent, 0.50); }
.extra-theme stack, .extra-theme scrolledwindow, .extra-theme viewport { background: transparent; }
.extra-theme .card { background: alpha(@surface, 0.84); border-color: alpha(@border, 0.90); border-top-color: @accent; }
.extra-theme .toolbar { background: alpha(@surface, 0.88); border-color: alpha(@border, 0.90); border-top-color: @accent; }
.extra-theme .feature-row, .extra-theme .metric-tile, .extra-theme .ip-card,
.extra-theme .result-text { background: alpha(@bg, 0.72); }
.extra-theme .social-link, .extra-theme .palette-option, .extra-theme .theme-choice,
.extra-theme .ip-chip { background: alpha(@surface, 0.82); }
.extra-theme .social-link:hover, .extra-theme .social-link:active,
.extra-theme .palette-option.selected, .extra-theme .theme-choice.selected,
.extra-theme .ip-chip:hover { background: @accent; color: @on_accent; }
.extra-theme .page-title, .extra-theme .card-title, .extra-theme .section-title,
.extra-theme .nav-group { color: @accent; }
.extra-theme .palette-panel { background: alpha(@surface, 0.96); }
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
