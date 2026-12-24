// modules/app/extra_themes.go
// Pop-culture themes unlocked by the About avatar easter egg, with their motifs and wallpapers.
// Used by style.go, settings.go, window.go and about.go; depends only on the standard library.
package main

import (
	"slices"
	"strings"
	"unicode"
)

// extraTheme is one unlockable theme: its canonical id, name catalog key,
// wallpaper asset, minimalist motif painter and complete colour palette.
type extraTheme struct {
	ID         string
	NameKey    string
	Motif      string
	Background string
	Dark       bool
	Colors     map[string]string
}

// extraThemes is the ordered catalog shown in Settings once unlocked.
var extraThemes = []extraTheme{
	{
		ID: "extra-matrix", NameKey: "extra.matrix", Motif: "matrix",
		Background: "assets/backgrounds/matrix.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#010a03", "surface": "#04170a", "sidebar": "#020f05", "border": "#1f8a3c",
			"text": "#e8ffef", "muted": "#7dffa8", "accent": "#39ff6a", "on_accent": "#001a05",
			"hover": "#0a2e16", "good": "#5cff8f", "danger": "#ff4d6d", "warn": "#ffe14d",
			"rx": "#39ff6a", "tx": "#00ffd5",
		},
	},
	{
		ID: "extra-evangelion", NameKey: "extra.evangelion", Motif: "evangelion",
		Background: "assets/backgrounds/evangelion.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#14050a", "surface": "#250a16", "sidebar": "#1b0710", "border": "#a12a45",
			"text": "#fff2e6", "muted": "#e89aaa", "accent": "#ff3d1f", "on_accent": "#ffffff",
			"hover": "#3a1023", "good": "#66ff99", "danger": "#ff2e55", "warn": "#ffd23f",
			"rx": "#ff4d1a", "tx": "#c46bff",
		},
	},
	{
		ID: "extra-berserk", NameKey: "extra.berserk", Motif: "berserk",
		Background: "assets/backgrounds/berserk.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#0d0707", "surface": "#1e0e0c", "sidebar": "#160909", "border": "#6e2620",
			"text": "#f5e8dd", "muted": "#b89282", "accent": "#ff1f2e", "on_accent": "#ffffff",
			"hover": "#35130f", "good": "#a8d96b", "danger": "#ff3355", "warn": "#ffb347",
			"rx": "#ff1f2e", "tx": "#ff9f5a",
		},
	},
	{
		ID: "extra-naruto", NameKey: "extra.naruto", Motif: "naruto",
		Background: "assets/backgrounds/naruto.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#0b1226", "surface": "#162346", "sidebar": "#101a35", "border": "#3553a0",
			"text": "#fff7e8", "muted": "#b8c6e8", "accent": "#ff7a00", "on_accent": "#1a0d00",
			"hover": "#20325f", "good": "#39ff9c", "danger": "#ff3b5c", "warn": "#ffd43b",
			"rx": "#ff7a00", "tx": "#3f8cff",
		},
	},
	{
		ID: "extra-onepiece", NameKey: "extra.onepiece", Motif: "onepiece",
		Background: "assets/backgrounds/onepiece.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#04131f", "surface": "#08263d", "sidebar": "#061b2d", "border": "#1d6c9e",
			"text": "#f4fbff", "muted": "#9dc8de", "accent": "#ff3b4e", "on_accent": "#ffffff",
			"hover": "#0d3553", "good": "#2ef2c8", "danger": "#ff4d6d", "warn": "#ffd84d",
			"rx": "#ff3b4e", "tx": "#ffd84d",
		},
	},
	{
		ID: "extra-cyberpunk", NameKey: "extra.cyberpunk", Motif: "cyberpunk",
		Background: "assets/backgrounds/cyberpunk.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#090416", "surface": "#180a2e", "sidebar": "#100720", "border": "#6b2fb3",
			"text": "#f9ecff", "muted": "#c59bff", "accent": "#00f5ff", "on_accent": "#041014",
			"hover": "#271047", "good": "#39ff9c", "danger": "#ff2e93", "warn": "#ffee00",
			"rx": "#00f5ff", "tx": "#ff2e93",
		},
	},
	{
		ID: "extra-vaporwave", NameKey: "extra.vaporwave", Motif: "vaporwave",
		Background: "assets/backgrounds/vaporwave.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#19072d", "surface": "#2a0f4a", "sidebar": "#210b3b", "border": "#8b3fd0",
			"text": "#fff0ff", "muted": "#d7a4ff", "accent": "#ff6fd8", "on_accent": "#240724",
			"hover": "#3b1666", "good": "#5ffbf1", "danger": "#ff4d8d", "warn": "#fffb7d",
			"rx": "#ff6fd8", "tx": "#5ffbf1",
		},
	},
	{
		ID: "extra-dragonball", NameKey: "extra.dragonball", Motif: "dragonball",
		Background: "assets/backgrounds/dragonball.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#170f05", "surface": "#2a1b08", "sidebar": "#201405", "border": "#a35c16",
			"text": "#fff7e0", "muted": "#e0b878", "accent": "#ff9f00", "on_accent": "#261200",
			"hover": "#3b260b", "good": "#5cff7a", "danger": "#ff3b3b", "warn": "#ffe43d",
			"rx": "#ff9f00", "tx": "#3fa9ff",
		},
	},
	{
		ID: "extra-zelda", NameKey: "extra.zelda", Motif: "zelda",
		Background: "assets/backgrounds/zelda.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#06160e", "surface": "#0d2a19", "sidebar": "#0a1f13", "border": "#2f7d4f",
			"text": "#f0fff4", "muted": "#a5d4b8", "accent": "#ffd23f", "on_accent": "#231a00",
			"hover": "#143d25", "good": "#4dff9c", "danger": "#ff5a6e", "warn": "#ffd23f",
			"rx": "#ffd23f", "tx": "#4dff9c",
		},
	},
	{
		ID: "extra-darksouls", NameKey: "extra.darksouls", Motif: "darksouls",
		Background: "assets/backgrounds/darksouls.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#0c0806", "surface": "#1d120c", "sidebar": "#150d09", "border": "#6e4a2d",
			"text": "#f8e7d2", "muted": "#c4a48a", "accent": "#ffb347", "on_accent": "#231200",
			"hover": "#2f1d12", "good": "#b9d36a", "danger": "#ff4d3b", "warn": "#ffb347",
			"rx": "#ffb347", "tx": "#ffe2a8",
		},
	},
	{
		ID: "extra-metalgear", NameKey: "extra.metalgear", Motif: "metalgear",
		Background: "assets/backgrounds/metalgear.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#090d0e", "surface": "#132024", "sidebar": "#0e1719", "border": "#37636b",
			"text": "#eff9fa", "muted": "#a6c2c7", "accent": "#ff6a00", "on_accent": "#1a0d00",
			"hover": "#1c3035", "good": "#4de8b8", "danger": "#ff4545", "warn": "#ffd447",
			"rx": "#ff6a00", "tx": "#4de8b8",
		},
	},
	{
		ID: "extra-callofduty", NameKey: "extra.callofduty", Motif: "callofduty",
		Background: "assets/backgrounds/callofduty.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#0c0f09", "surface": "#1a2012", "sidebar": "#12170d", "border": "#556b2f",
			"text": "#f4f7e8", "muted": "#afbd83", "accent": "#ffc400", "on_accent": "#1a1400",
			"hover": "#28321a", "good": "#8cff5c", "danger": "#ff4b3e", "warn": "#ffc400",
			"rx": "#ffc400", "tx": "#8cff5c",
		},
	},
	{
		ID: "extra-assassinscreed", NameKey: "extra.assassinscreed", Motif: "assassinscreed",
		Background: "assets/backgrounds/assassinscreed.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#0a1420", "surface": "#12253a", "sidebar": "#0d1b2c", "border": "#2f6fa3",
			"text": "#f4f9ff", "muted": "#a8c8e8", "accent": "#ff2e2e", "on_accent": "#ffffff",
			"hover": "#1a3555", "good": "#39ffb0", "danger": "#ff3b3b", "warn": "#ffd84d",
			"rx": "#ff2e2e", "tx": "#4fc3ff",
		},
	},
	{
		ID: "extra-usa", NameKey: "extra.usa", Motif: "usa",
		Background: "assets/backgrounds/usa.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#07101f", "surface": "#10213b", "sidebar": "#0a1629", "border": "#2f5b9e",
			"text": "#f5f8ff", "muted": "#a9bddb", "accent": "#ff3b4e", "on_accent": "#ffffff",
			"hover": "#17325a", "good": "#36d399", "danger": "#ff5a6a", "warn": "#ffd447",
			"rx": "#ff3b4e", "tx": "#4d8dff",
		},
	},
	{
		ID: "extra-cuba", NameKey: "extra.cuba", Motif: "cuba",
		Background: "assets/backgrounds/cuba.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#06131c", "surface": "#0e2430", "sidebar": "#091a24", "border": "#2e718d",
			"text": "#f4fbff", "muted": "#9fc4d2", "accent": "#ef3340", "on_accent": "#ffffff",
			"hover": "#173746", "good": "#3de0a0", "danger": "#ff4d5e", "warn": "#ffd84d",
			"rx": "#ef3340", "tx": "#3d8bff",
		},
	},
	{
		ID: "extra-comunismo", NameKey: "extra.comunismo", Motif: "comunismo",
		Background: "assets/backgrounds/comunismo.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#120404", "surface": "#240808", "sidebar": "#1a0606", "border": "#8a1f1f",
			"text": "#fff0e6", "muted": "#d9a3a3", "accent": "#ff2a2a", "on_accent": "#ffffff",
			"hover": "#381010", "good": "#7ce38b", "danger": "#ff4d4d", "warn": "#ffd23f",
			"rx": "#ff2a2a", "tx": "#ffd23f",
		},
	},
	{
		ID: "extra-dexter", NameKey: "extra.dexter", Motif: "dexter",
		Background: "assets/backgrounds/dexter.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#081214", "surface": "#102225", "sidebar": "#0b191b", "border": "#1f5c63",
			"text": "#f0fbfb", "muted": "#95bcc0", "accent": "#d7263d", "on_accent": "#ffffff",
			"hover": "#173034", "good": "#3ddc97", "danger": "#ff3b4e", "warn": "#ffd166",
			"rx": "#d7263d", "tx": "#4dd0c8",
		},
	},
	{
		ID: "extra-money", NameKey: "extra.money", Motif: "money",
		Background: "assets/backgrounds/money.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#04130a", "surface": "#0b2414", "sidebar": "#071b0e", "border": "#2c6e3f",
			"text": "#effff3", "muted": "#9cc7a8", "accent": "#39ff88", "on_accent": "#03210d",
			"hover": "#12351f", "good": "#39ff88", "danger": "#ff4d6d", "warn": "#ffd23f",
			"rx": "#39ff88", "tx": "#ffd23f",
		},
	},
	{
		ID: "extra-gta6", NameKey: "extra.gta6", Motif: "gta6",
		Background: "assets/backgrounds/gta6.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#12061f", "surface": "#23103b", "sidebar": "#190a2b", "border": "#7a3fb8",
			"text": "#fff2ff", "muted": "#d5a9ea", "accent": "#ff46b5", "on_accent": "#1a0616",
			"hover": "#321552", "good": "#3dffb0", "danger": "#ff4d6d", "warn": "#ffb347",
			"rx": "#ff46b5", "tx": "#ffb347",
		},
	},
	{
		ID: "extra-japon", NameKey: "extra.japon", Motif: "japon",
		Background: "assets/backgrounds/japon.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#0c0a18", "surface": "#19152e", "sidebar": "#121024", "border": "#4a447a",
			"text": "#fff7f2", "muted": "#c3bbd9", "accent": "#ff4d5a", "on_accent": "#ffffff",
			"hover": "#242043", "good": "#5de2a5", "danger": "#ff4d5a", "warn": "#ffd27d",
			"rx": "#ff4d5a", "tx": "#ffd7a8",
		},
	},
	{
		ID: "extra-espana", NameKey: "extra.espana", Motif: "espana",
		Background: "assets/backgrounds/espana.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#180606", "surface": "#2b0c0c", "sidebar": "#200909", "border": "#9e2a2a",
			"text": "#fff5e8", "muted": "#e0b6a6", "accent": "#ffc400", "on_accent": "#241800",
			"hover": "#3d1414", "good": "#5de28f", "danger": "#ff4d4d", "warn": "#ffc400",
			"rx": "#ffc400", "tx": "#ff5a5f",
		},
	},
	{
		ID: "extra-toxic", NameKey: "extra.toxic", Motif: "toxic",
		Background: "assets/backgrounds/toxic.jpg", Dark: true,
		Colors: map[string]string{
			"bg": "#0a0e08", "surface": "#171f10", "sidebar": "#10160b", "border": "#4f6b28",
			"text": "#f7ffe9", "muted": "#b7c99a", "accent": "#b6ff3b", "on_accent": "#142000",
			"hover": "#253117", "good": "#b6ff3b", "danger": "#ff4d4d", "warn": "#ffe14d",
			"rx": "#b6ff3b", "tx": "#39ffd0",
		},
	},
}

// extraThemeByID returns the extra theme with the given canonical identifier.
func extraThemeByID(id string) (extraTheme, bool) {
	for _, ex := range extraThemes {
		if ex.ID == id {
			return ex, true
		}
	}
	return extraTheme{}, false
}

// isExtraThemeID reports whether id names an unlockable extra theme.
func isExtraThemeID(id string) bool {
	_, ok := extraThemeByID(id)
	return ok
}

// extraThemeIDForMotif returns the identifier of a motif, or "".
func extraThemeIDForMotif(motif string) string {
	for _, ex := range extraThemes {
		if ex.Motif == motif {
			return ex.ID
		}
	}
	return ""
}

// extraThemeAliases lists extra accepted names when redeeming each theme.
var extraThemeAliases = map[string][]string{
	"extra-usa":       {"Estados Unidos", "EEUU", "EE. UU.", "United States", "America"},
	"extra-cuba":      {"República de Cuba", "Republic of Cuba"},
	"extra-comunismo": {"Communism", "Comunista"},
	"extra-dexter":    {"Dexter Morgan"},
	"extra-money":     {"Dinero", "Cash", "Billetes"},
	"extra-gta6":      {"GTA VI", "GTA 6", "Grand Theft Auto VI", "Grand Theft Auto 6", "GTA"},
	"extra-japon":     {"Japón", "Japan", "JAPON"},
	"extra-espana":    {"España", "Espana", "Spain"},
	"extra-toxic":     {"Tóxico", "Toxico", "Toxicity"},
}

// normalizeThemeLookup folds case, accents, spaces and punctuation so typed
// theme names match regardless of capitalization or spelling variants.
func normalizeThemeLookup(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch r {
		case 'á', 'à', 'ä', 'â', 'ã':
			r = 'a'
		case 'é', 'è', 'ë', 'ê':
			r = 'e'
		case 'í', 'ì', 'ï', 'î':
			r = 'i'
		case 'ó', 'ò', 'ö', 'ô', 'õ':
			r = 'o'
		case 'ú', 'ù', 'ü', 'û':
			r = 'u'
		case 'ñ':
			r = 'n'
		case 'ç':
			r = 'c'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// extraThemeNameKeys returns every normalized label and alias that redeems ex.
func extraThemeNameKeys(ex extraTheme) []string {
	raw := []string{
		ex.ID,
		strings.TrimPrefix(ex.ID, "extra-"),
		ex.NameKey,
		strings.TrimPrefix(ex.NameKey, "extra."),
	}
	if pair, ok := catalog[ex.NameKey]; ok {
		raw = append(raw, pair[0], pair[1])
	}
	raw = append(raw, extraThemeAliases[ex.ID]...)
	keys := make([]string, 0, len(raw))
	for _, name := range raw {
		if key := normalizeThemeLookup(name); key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// findExtraThemeByName returns the special theme matching a typed name.
func findExtraThemeByName(name string) (extraTheme, bool) {
	key := normalizeThemeLookup(name)
	if key == "" {
		return extraTheme{}, false
	}
	for _, ex := range extraThemes {
		if slices.Contains(extraThemeNameKeys(ex), key) {
			return ex, true
		}
	}
	return extraTheme{}, false
}

// addUnlockedTheme appends an extra theme id to the unlocked list once.
func addUnlockedTheme(list []string, id string) ([]string, bool) {
	if !isExtraThemeID(id) || slices.Contains(list, id) {
		return list, false
	}
	return append(list, id), true
}

// sanitizeUnlockedThemes keeps valid unique extra theme ids in stored order.
func sanitizeUnlockedThemes(in []string) []string {
	var out []string
	for _, id := range in {
		out, _ = addUnlockedTheme(out, id)
	}
	return out
}
