// modules/app/style.go
// The stylesheet of the native GUI: selectable palettes over one set of rules.
// Used by window.go and sections.go; depends only on the standard library.
package main

import "strings"

// themeSpec is one selectable appearance: its identifier, whether it uses the
// dark GTK preference, and the palette referenced as @name in cssRules.
type themeSpec struct {
	ID     string
	Dark   bool
	Colors map[string]string
}

var themeKeys = [...]string{
	"bg", "surface", "sidebar", "border", "text", "muted",
	"accent", "on_accent", "hover", "good", "danger", "warn",
	"rx", "tx",
}

func newTheme(id string, dark bool, cols [14]string) themeSpec {
	colors := make(map[string]string, len(themeKeys))
	for i, key := range themeKeys {
		colors[key] = cols[i]
	}
	return themeSpec{ID: id, Dark: dark, Colors: colors}
}

// themes holds every palette. "light" and "dark" are the base palettes used
// by "auto"; the rest are the selectable named themes. Every theme must
// define all colour names referenced by cssRules; style_test.go enforces it.
var themes = map[string]themeSpec{
	"light": newTheme("light", false, [14]string{
		"#f4f6fa", "#ffffff", "#edf1f7", "#dce3ed", "#18212f", "#5f6b7d",
		"#2563eb", "#ffffff", "#e3eaf4", "#16805a", "#c62828", "#b45309",
		"#2563eb", "#d97706",
	}),
	"dark": newTheme("dark", true, [14]string{
		"#0f141b", "#181f2a", "#131922", "#2a3442", "#e7ecf4", "#98a5b8",
		"#6aa2ff", "#08101f", "#222c3a", "#6fd39a", "#f28b82", "#f5b85c",
		"#6aa2ff", "#f5a524",
	}),
	"oled": newTheme("oled", true, [14]string{
		"#000000", "#0b0b0b", "#000000", "#242424", "#f5f5f5", "#9a9a9a",
		"#ffffff", "#000000", "#171717", "#8fdc9b", "#ff7a7a", "#ffd166",
		"#ffffff", "#a3a3a3",
	}),
	"matrix": newTheme("matrix", true, [14]string{
		"#000000", "#041004", "#000000", "#143d14", "#c8ffc8", "#5fa85f",
		"#00ff41", "#001a00", "#0a220a", "#3dff7a", "#ff5555", "#ffe066",
		"#00ff41", "#2f9e55",
	}),
	"summer": newTheme("summer", false, [14]string{
		"#fffbe6", "#ffffff", "#fff3c4", "#f1de9b", "#33270a", "#8a7440",
		"#ff8c00", "#ffffff", "#ffeaa8", "#1f8a70", "#d64545", "#b86e00",
		"#1e90ff", "#ff8c00",
	}),
	"winter": newTheme("winter", false, [14]string{
		"#f2f8ff", "#ffffff", "#e1eefc", "#c2d7ee", "#102a43", "#607d9b",
		"#5b9bd5", "#ffffff", "#d4e6f8", "#2f8f83", "#c0392b", "#b7791f",
		"#4aa3df", "#8a99ad",
	}),
	"pinky": newTheme("pinky", false, [14]string{
		"#fff0f8", "#ffffff", "#ffe0f0", "#f6b6d8", "#3d1230", "#9a5f83",
		"#e83e9a", "#ffffff", "#ffd0e8", "#2e9e7a", "#d6336c", "#b7791f",
		"#ff59b0", "#9b6bff",
	}),
	"cyberpunk": newTheme("cyberpunk", true, [14]string{
		"#120318", "#1d0a29", "#0c0210", "#4a1a66", "#f6e9ff", "#b68ad9",
		"#00f0ff", "#050014", "#2d1240", "#3dffb0", "#ff2e88", "#ffe66d",
		"#00f0ff", "#ff2e88",
	}),
	"dracula": newTheme("dracula", true, [14]string{
		"#282a36", "#343746", "#21222c", "#44475a", "#f8f8f2", "#b0b3c6",
		"#bd93f9", "#191a21", "#44475a", "#50fa7b", "#ff5555", "#f1fa8c",
		"#bd93f9", "#ff79c6",
	}),
	"nord": newTheme("nord", true, [14]string{
		"#2e3440", "#3b4252", "#272c36", "#4c566a", "#eceff4", "#a3abbd",
		"#88c0d0", "#2e3440", "#434c5e", "#a3be8c", "#bf616a", "#ebcb8b",
		"#88c0d0", "#d08770",
	}),
	"tokyo-night": newTheme("tokyo-night", true, [14]string{
		"#1a1b26", "#24283b", "#16161e", "#414868", "#c0caf5", "#7a88c2",
		"#7aa2f7", "#15161e", "#2f3549", "#9ece6a", "#f7768e", "#e0af68",
		"#7aa2f7", "#bb9af7",
	}),
	"sunset": newTheme("sunset", true, [14]string{
		"#1f1020", "#2c1630", "#180b19", "#4b274f", "#ffe8dc", "#c39aa8",
		"#ff7e5f", "#1f0f12", "#3a1d3d", "#6fd6a8", "#ff4d6d", "#ffd166",
		"#ff9a5a", "#c77dff",
	}),
	"sunrise": newTheme("sunrise", false, [14]string{
		"#fff7e8", "#fffdf7", "#ffefd6", "#f5d8b0", "#3a2412", "#947353",
		"#e98a3a", "#ffffff", "#ffe4c2", "#2f9d7a", "#d9534f", "#b7791f",
		"#f2a65a", "#e85d9a",
	}),
	"forest": newTheme("forest", true, [14]string{
		"#0f1b12", "#17251a", "#0a130c", "#2d4631", "#dcebdc", "#91ab92",
		"#77b255", "#0c160d", "#223628", "#8fd694", "#e06c75", "#d7b36a",
		"#77b255", "#b08968",
	}),
	"ocean": newTheme("ocean", true, [14]string{
		"#041c2c", "#072a3d", "#031520", "#14465e", "#dff7ff", "#82b3c4",
		"#1ec8c8", "#031820", "#0b384f", "#55e6c1", "#ff6b81", "#ffd166",
		"#22d3ee", "#3b82f6",
	}),
	"lavender": newTheme("lavender", false, [14]string{
		"#f7f2ff", "#ffffff", "#ede3ff", "#d5c4f5", "#2b1b45", "#7f6b9f",
		"#8b5cf6", "#ffffff", "#e4d7ff", "#2e9d78", "#d6456b", "#a66a00",
		"#8b5cf6", "#d08bff",
	}),
	"rose-gold": newTheme("rose-gold", false, [14]string{
		"#fdf5f0", "#fffdfb", "#f8e8dc", "#e8cbb9", "#402a22", "#9b7768",
		"#c97b84", "#ffffff", "#f3d9cb", "#4c9a7d", "#c25454", "#b3832e",
		"#d98a92", "#d4a24c",
	}),
	"cherry": newTheme("cherry", false, [14]string{
		"#fff5f5", "#ffffff", "#ffe3e3", "#ffc1c1", "#3d1414", "#9c5f5f",
		"#d9263a", "#ffffff", "#ffd6d6", "#2d9a72", "#b71c1c", "#b26a00",
		"#e63946", "#ff6b9a",
	}),
	"coffee": newTheme("coffee", false, [14]string{
		"#faf3ea", "#fffdf9", "#f1e4d3", "#dcc6ab", "#35271b", "#8f7863",
		"#a66a3f", "#ffffff", "#ecd8c1", "#5f8f63", "#c0392b", "#b7791f",
		"#b8734b", "#8a6a4f",
	}),
	"mocha": newTheme("mocha", true, [14]string{
		"#241812", "#322018", "#1b110c", "#513626", "#f2e5d8", "#b89c88",
		"#c08552", "#1a100a", "#433024", "#8bc38b", "#e56b6f", "#e6c07b",
		"#c08552", "#d9b38c",
	}),
	"mint": newTheme("mint", false, [14]string{
		"#f1fff8", "#ffffff", "#def7ea", "#b8e6d0", "#123528", "#5c917d",
		"#1fbf8f", "#ffffff", "#d2f3e3", "#128a65", "#d1495b", "#b7791f",
		"#2ec4b6", "#48b3a4",
	}),
	"peach": newTheme("peach", false, [14]string{
		"#fff6ef", "#ffffff", "#ffe9d9", "#f6cfb4", "#3a2115", "#a07664",
		"#ff7f50", "#ffffff", "#ffdfcc", "#2f9e7d", "#d64545", "#b7791f",
		"#ff8b5e", "#ffb38a",
	}),
	"sakura": newTheme("sakura", false, [14]string{
		"#fff7f9", "#ffffff", "#ffe8ee", "#f6c9d5", "#3d1b25", "#9e6f7d",
		"#f06292", "#ffffff", "#ffdbe5", "#3aa18a", "#d93a4b", "#b7791f",
		"#f06292", "#ef8a8a",
	}),
	"amber": newTheme("amber", true, [14]string{
		"#151003", "#211a08", "#0e0b02", "#433416", "#fff2c8", "#bda766",
		"#ffbf00", "#1a1300", "#30250d", "#9be07f", "#ff6b57", "#ffd54f",
		"#ffbf00", "#ff9f1c",
	}),
	"neon": newTheme("neon", true, [14]string{
		"#07000f", "#10061c", "#05000a", "#34154d", "#f3e8ff", "#a88ac7",
		"#39ff14", "#061400", "#1e0d30", "#39ff14", "#ff2bd6", "#00f0ff",
		"#39ff14", "#00f0ff",
	}),
	"ghost": newTheme("ghost", false, [14]string{
		"#f5f6f8", "#ffffff", "#e8eaee", "#cfd3da", "#16181d", "#686e7a",
		"#4b5563", "#ffffff", "#dde0e6", "#2f7d62", "#b23a48", "#9a6b12",
		"#4b5563", "#8b93a1",
	}),
	"carbon": newTheme("carbon", true, [14]string{
		"#0d0e10", "#17191c", "#090a0b", "#2f3237", "#e8eaed", "#9aa0a8",
		"#b0b6bf", "#111214", "#24272b", "#7ec89a", "#e06c75", "#d6b66b",
		"#c2c7ce", "#7d8590",
	}),
	"arctic": newTheme("arctic", false, [14]string{
		"#f4fbff", "#ffffff", "#e2f3fc", "#bfe0f2", "#102c3d", "#64879a",
		"#36a9c9", "#ffffff", "#d5eefb", "#2d9b83", "#c04b58", "#a7791f",
		"#36a9c9", "#8bdfe8",
	}),
	"blood": newTheme("blood", true, [14]string{
		"#120000", "#1f0505", "#0a0000", "#4a1010", "#ffe1e1", "#c18484",
		"#ff2e2e", "#ffffff", "#330909", "#d97a7a", "#ff5c5c", "#ffb84d",
		"#ff2e2e", "#7a1010",
	}),
	"royal": newTheme("royal", true, [14]string{
		"#120b2e", "#1b1240", "#0b0720", "#3a2d70", "#f2e9ff", "#b4a3d9",
		"#d4af37", "#1a1200", "#2a2058", "#6fd6a8", "#ff6b7a", "#f5c542",
		"#d4af37", "#9b7bff",
	}),
	"galaxy": newTheme("galaxy", true, [14]string{
		"#0a0620", "#130c33", "#06031a", "#312063", "#efe8ff", "#a99bd4",
		"#c26bff", "#140021", "#22164d", "#6fe0c8", "#ff5fa2", "#ffd166",
		"#c26bff", "#ff4fd8",
	}),
	"aurora": newTheme("aurora", true, [14]string{
		"#03110f", "#08201c", "#020b09", "#12453a", "#dcfff5", "#80bfae",
		"#35f2b1", "#021710", "#0e322b", "#35f2b1", "#ff6b81", "#ffd166",
		"#35f2b1", "#35d6ff",
	}),
	"desert": newTheme("desert", false, [14]string{
		"#fbf2e3", "#fffdf8", "#f3e3ca", "#dec5a3", "#38281a", "#8f765b",
		"#c96f4a", "#ffffff", "#efd9ba", "#5d8f68", "#b84a3a", "#a9771f",
		"#c96f4a", "#a67c52",
	}),
	"tropical": newTheme("tropical", false, [14]string{
		"#f0fffb", "#ffffff", "#dcf9f2", "#a9e6d8", "#0d322e", "#5d8c84",
		"#00b8a9", "#ffffff", "#cbf4eb", "#5fbf3f", "#d9534f", "#e08a00",
		"#00b8a9", "#ff7f50",
	}),
	"candy": newTheme("candy", false, [14]string{
		"#fff5fc", "#ffffff", "#ffe6f6", "#f4bfe2", "#3b2140", "#956d9e",
		"#ff5fb0", "#ffffff", "#ffd8ef", "#35a88b", "#d6457a", "#a66a00",
		"#ff70bd", "#7fc8ff",
	}),
	"plasma": newTheme("plasma", true, [14]string{
		"#100018", "#190526", "#09000f", "#3b1355", "#ffe8ff", "#b88fce",
		"#ff3df2", "#1a0016", "#28103b", "#54f0c8", "#ff4f6d", "#ffd166",
		"#ff3df2", "#43e8ff",
	}),
	"slate": newTheme("slate", true, [14]string{
		"#1e2329", "#2a3139", "#171b20", "#414b56", "#f1f4f7", "#a6b1bc",
		"#5b8fb9", "#ffffff", "#353e48", "#79c29a", "#e06c75", "#d9b36c",
		"#5b8fb9", "#9fb4c7",
	}),
	"lemon": newTheme("lemon", false, [14]string{
		"#fffdf0", "#ffffff", "#fff8cc", "#ecdf8a", "#2f2b0a", "#857e40",
		"#c9b400", "#1f1a00", "#fff3ad", "#4f9f45", "#c0392b", "#b78600",
		"#9bbf00", "#d4c400",
	}),
	"midnight": newTheme("midnight", true, [14]string{
		"#050a1a", "#0b1430", "#030612", "#1e2d5c", "#dce6ff", "#8394c2",
		"#4f6bff", "#ffffff", "#14214a", "#5fd6b0", "#ff5c7a", "#ffd166",
		"#4f6bff", "#7f5cff",
	}),
	"ruby": newTheme("ruby", true, [14]string{
		"#190508", "#26090f", "#100305", "#541822", "#ffe4ea", "#c08b96",
		"#e0115f", "#ffffff", "#3a0d18", "#7fd6a4", "#ff3355", "#ffc16b",
		"#e0115f", "#ff6b8a",
	}),
	"sapphire": newTheme("sapphire", true, [14]string{
		"#040d24", "#0a1a3d", "#020817", "#17356d", "#e6f0ff", "#839bc7",
		"#1e6cff", "#ffffff", "#112a5c", "#5fe0b0", "#ff5c6c", "#ffd166",
		"#1e6cff", "#4fc3ff",
	}),
	"peacock": newTheme("peacock", true, [14]string{
		"#041a1c", "#08292c", "#021011", "#145157", "#dcfffb", "#7db5b3",
		"#14b8a6", "#031413", "#0d3a3e", "#34d399", "#ff6b6b", "#f5c542",
		"#14b8a6", "#2563eb",
	}),
}

// resolveTheme returns the palette for id. "auto" follows the system dark
// preference; an unknown id falls back to the light palette.
func resolveTheme(id string, systemDark bool) themeSpec {
	if id == "auto" {
		if systemDark {
			return themes["dark"]
		}
		return themes["light"]
	}
	if spec, ok := themes[id]; ok {
		return spec
	}
	return themes["light"]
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
.theme-dot { min-width: 11px; min-height: 11px; border-radius: 50%; border: 1px solid @border; }
.nav-item.selected .theme-dot { border-color: @on_accent; }
.page-title { font-size: 26px; font-weight: bold; letter-spacing: -0.3px; }
.title-big { font-size: 26px; font-weight: bold; }
.section-title { font-size: 16px; font-weight: bold; margin-top: 10px; }
.card { background: @surface; border: 1px solid @border; border-radius: 14px; padding: 18px; }
.chart-card { padding: 20px; }
.error-card { border-color: @danger; }
.stat-card { padding: 14px 16px; }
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
progressbar trough { min-height: 7px; border-radius: 99px; background: @hover; border: none; }
progressbar progress { margin: 0; min-height: 7px; border-radius: 99px; background: @accent; border: none; }
progressbar.rx progress { background: @rx; }
progressbar.tx progress { background: @tx; }
progressbar.accent progress { background: @accent; }
button, .nav-item, .ip-chip, .copy-chip, button.social-link {
  transition-property: background-color, color, border-color, box-shadow;
  transition-duration: 140ms;
  transition-timing-function: ease;
}
`

// stylesheet builds the CSS of the resolved theme, including the primary
// colour swatch of every theme choice.
func stylesheet(theme themeSpec) string {
	var out strings.Builder
	for _, key := range themeKeys {
		out.WriteString("@define-color " + key + " " + theme.Colors[key] + ";\n")
	}
	out.WriteString(cssRules)
	for _, id := range themeChoices {
		color := themes["light"].Colors["accent"]
		if id != "auto" {
			color = themes[id].Colors["accent"]
		}
		out.WriteString(".theme-dot-" + id + " { background-color: " + color + "; }\n")
	}
	return out.String()
}

// chartPalette returns the first-series, second-series and grid colours for
// the charts of the resolved theme.
func chartPalette(theme themeSpec) (first, second, grid string) {
	p := theme.Colors
	return p["rx"], p["tx"], p["border"]
}
