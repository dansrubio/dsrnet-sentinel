// modules/app/prefs.go
// User preferences of the native GUI (language, theme, refresh), stored as gui.json.
// Used by main.go and the settings pages; depends only on the standard library.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// prefsFile is the file name inside the application config directory. It is
// separate from config.toml so the GUI never rewrites the user's settings.
const prefsFile = "gui.json"

// defaultRefreshSecs is the data reload interval until the user changes it.
const defaultRefreshSecs = 1

var (
	refreshChoices = []int{1, 2, 5}
	themeChoices   = []string{
		"auto",
		"oled", "matrix", "summer", "winter", "pinky",
		"cyberpunk", "dracula", "nord", "tokyo-night", "sunset",
		"sunrise", "forest", "ocean", "lavender", "rose-gold",
		"cherry", "coffee", "mocha", "mint", "peach",
		"sakura", "amber", "neon", "ghost", "carbon",
		"arctic", "blood", "royal", "galaxy", "aurora",
		"desert", "tropical", "candy", "plasma", "slate",
		"lemon", "midnight", "ruby", "sapphire", "peacock",
	}
	// themeAliases migrates preferences saved before themes were renamed:
	// light/dark moved to the automatic theme and the old combined OLED
	// Matrix choice became Matrix.
	themeAliases = map[string]string{
		"light":       "auto",
		"dark":        "auto",
		"oled-matrix": "matrix",
	}
)

type prefs struct {
	Language    lang   `json:"language"`
	Theme       string `json:"theme"`
	RefreshSecs int    `json:"refresh_seconds"`
	AutoRefresh bool   `json:"auto_refresh"`
}

func defaultPrefs(l lang) prefs {
	return prefs{Language: l, Theme: "auto", RefreshSecs: defaultRefreshSecs, AutoRefresh: true}
}

// loadPrefs reads path over the defaults. A missing file is not an error;
// unsupported values fall back to their default. On error the defaults are
// returned together with it.
func loadPrefs(path string, fallback lang) (prefs, error) {
	def := defaultPrefs(fallback)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return def, fmt.Errorf("preferences: %w", err)
	}
	p := def
	if err := json.Unmarshal(data, &p); err != nil {
		return def, fmt.Errorf("preferences: %q: %w", path, err)
	}
	if p.Language != langES && p.Language != langEN {
		p.Language = def.Language
	}
	if alias, ok := themeAliases[p.Theme]; ok {
		p.Theme = alias
	}
	if !slices.Contains(themeChoices, p.Theme) {
		p.Theme = def.Theme
	}
	if !slices.Contains(refreshChoices, p.RefreshSecs) {
		p.RefreshSecs = def.RefreshSecs
	}
	return p, nil
}

// save writes the preferences to path, replacing the file atomically.
func (p prefs) save(path string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("preferences: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("preferences: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("preferences: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("preferences: %w", err)
	}
	return nil
}
