// modules/app/extra_themes.go
// Pop-culture themes unlocked by the About avatar easter egg, with their motifs.
// Used by style.go, settings.go, window.go and about.go; depends only on the standard library.
package main

// extraTheme is one unlockable theme: its canonical id, name catalog key,
// minimalist motif painter and complete colour palette.
type extraTheme struct {
	ID      string
	NameKey string
	Motif   string
	Dark    bool
	Colors  map[string]string
}

// extraThemes is the ordered catalog shown in Settings once unlocked.
var extraThemes = []extraTheme{
	{
		ID: "extra-matrix", NameKey: "extra.matrix", Motif: "matrix", Dark: true,
		Colors: map[string]string{
			"bg": "#020a04", "surface": "#06140a", "sidebar": "#041008", "border": "#124d22",
			"text": "#b9ffcf", "muted": "#4f9c68", "accent": "#22c55e", "on_accent": "#021a0a",
			"hover": "#0d2a14", "good": "#4ade80", "danger": "#ff6b6b", "warn": "#facc15",
			"rx": "#22c55e", "tx": "#86efac",
		},
	},
	{
		ID: "extra-terminal", NameKey: "extra.terminal", Motif: "terminal", Dark: true,
		Colors: map[string]string{
			"bg": "#000000", "surface": "#0a0f0a", "sidebar": "#050805", "border": "#1f3a1f",
			"text": "#d7ffd7", "muted": "#6b9a6b", "accent": "#00ff66", "on_accent": "#001a08",
			"hover": "#102410", "good": "#00ff66", "danger": "#ff5555", "warn": "#ffcc00",
			"rx": "#00ff66", "tx": "#aaffcc",
		},
	},
	{
		ID: "extra-evangelion", NameKey: "extra.evangelion", Motif: "evangelion", Dark: true,
		Colors: map[string]string{
			"bg": "#120710", "surface": "#1b0b17", "sidebar": "#160913", "border": "#4a1d2e",
			"text": "#f4e9dc", "muted": "#b08b8b", "accent": "#ff4d1a", "on_accent": "#ffffff",
			"hover": "#2c1224", "good": "#7bd88f", "danger": "#ff3b30", "warn": "#ffb000",
			"rx": "#ff6a00", "tx": "#9b5cff",
		},
	},
	{
		ID: "extra-berserk", NameKey: "extra.berserk", Motif: "berserk", Dark: true,
		Colors: map[string]string{
			"bg": "#0b0908", "surface": "#15110f", "sidebar": "#100d0b", "border": "#3a2822",
			"text": "#ebe0d4", "muted": "#9a8375", "accent": "#c1121f", "on_accent": "#ffffff",
			"hover": "#241914", "good": "#8f9e6b", "danger": "#e63946", "warn": "#d4a373",
			"rx": "#c1121f", "tx": "#d4a373",
		},
	},
	{
		ID: "extra-naruto", NameKey: "extra.naruto", Motif: "naruto", Dark: true,
		Colors: map[string]string{
			"bg": "#0d1220", "surface": "#151c2e", "sidebar": "#111728", "border": "#27324d",
			"text": "#f4f1e8", "muted": "#a5b0c7", "accent": "#ff7a18", "on_accent": "#1a0d00",
			"hover": "#1e2940", "good": "#4ade80", "danger": "#ef4444", "warn": "#facc15",
			"rx": "#ff7a18", "tx": "#3b82f6",
		},
	},
	{
		ID: "extra-onepiece", NameKey: "extra.onepiece", Motif: "onepiece", Dark: true,
		Colors: map[string]string{
			"bg": "#06131c", "surface": "#0a1d2b", "sidebar": "#081824", "border": "#16405a",
			"text": "#f2f7fa", "muted": "#93b3c4", "accent": "#e63946", "on_accent": "#ffffff",
			"hover": "#102c3e", "good": "#2ec4b6", "danger": "#ef476f", "warn": "#ffd166",
			"rx": "#e63946", "tx": "#ffd166",
		},
	},
	{
		ID: "extra-cyberpunk", NameKey: "extra.cyberpunk", Motif: "cyberpunk", Dark: true,
		Colors: map[string]string{
			"bg": "#0a0614", "surface": "#120a20", "sidebar": "#0e0819", "border": "#32204d",
			"text": "#f7e9ff", "muted": "#a98fc4", "accent": "#00f0ff", "on_accent": "#041014",
			"hover": "#1e1230", "good": "#39ff88", "danger": "#ff2d7a", "warn": "#ffe600",
			"rx": "#00f0ff", "tx": "#ff2d7a",
		},
	},
	{
		ID: "extra-vaporwave", NameKey: "extra.vaporwave", Motif: "vaporwave", Dark: true,
		Colors: map[string]string{
			"bg": "#160a24", "surface": "#21103a", "sidebar": "#1b0c30", "border": "#4a2770",
			"text": "#fce7ff", "muted": "#b99bd8", "accent": "#ff71ce", "on_accent": "#240724",
			"hover": "#2e1650", "good": "#5ffbf1", "danger": "#ff4d6d", "warn": "#fffb96",
			"rx": "#ff71ce", "tx": "#5ffbf1",
		},
	},
	{
		ID: "extra-dragonball", NameKey: "extra.dragonball", Motif: "dragonball", Dark: true,
		Colors: map[string]string{
			"bg": "#14100a", "surface": "#20180d", "sidebar": "#191306", "border": "#4d3a1c",
			"text": "#fff4d6", "muted": "#c0a878", "accent": "#ff8c00", "on_accent": "#261200",
			"hover": "#2b2110", "good": "#65d46e", "danger": "#ef4444", "warn": "#ffd93d",
			"rx": "#ff8c00", "tx": "#42a5f5",
		},
	},
	{
		ID: "extra-zelda", NameKey: "extra.zelda", Motif: "zelda", Dark: true,
		Colors: map[string]string{
			"bg": "#08130f", "surface": "#0c1c15", "sidebar": "#0a1711", "border": "#234736",
			"text": "#e9f5ec", "muted": "#90ad9b", "accent": "#d4af37", "on_accent": "#231a00",
			"hover": "#12291e", "good": "#55c98a", "danger": "#e05a5a", "warn": "#e6c34a",
			"rx": "#d4af37", "tx": "#4ade80",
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
