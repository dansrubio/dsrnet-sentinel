// modules/app/prefs.go
// User preferences of the native GUI (language, theme, refresh, options), stored as gui.json.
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

var refreshChoices = []int{1, 2, 5, 10, 30}

type prefs struct {
	Language            lang                `json:"language"`
	Theme               string              `json:"theme"`
	RefreshSecs         int                 `json:"refresh_seconds"`
	AutoRefresh         bool                `json:"auto_refresh"`
	Compact             bool                `json:"compact"`
	ReduceMotion        bool                `json:"reduce_motion"`
	StartPaused         bool                `json:"start_paused"`
	ChartFill           bool                `json:"chart_fill"`
	ExtrasUnlocked      bool                `json:"extras_unlocked"`
	UnlockedThemes      []string            `json:"unlocked_themes,omitempty"`
	TrafficThresholdMib float64             `json:"traffic_threshold_mib"`
	LatencyThresholdMS  float64             `json:"latency_threshold_ms"`
	Profiles            []appearanceProfile `json:"appearance_profiles,omitempty"`
}

func defaultPrefs(l lang) prefs {
	return prefs{
		Language: l, Theme: defaultThemeID, RefreshSecs: defaultRefreshSecs,
		AutoRefresh: true, ChartFill: true,
	}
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
	p.Theme = normalizeThemeID(p.Theme)
	p.UnlockedThemes = sanitizeUnlockedThemes(p.UnlockedThemes)
	if isExtraThemeID(p.Theme) {
		p.ExtrasUnlocked = true
		p.UnlockedThemes, _ = addUnlockedTheme(p.UnlockedThemes, p.Theme)
	}
	if len(p.UnlockedThemes) > 0 {
		p.ExtrasUnlocked = true
	}
	if !slices.Contains(refreshChoices, p.RefreshSecs) {
		p.RefreshSecs = def.RefreshSecs
	}
	p.TrafficThresholdMib = sanitizeThreshold(p.TrafficThresholdMib, maxTrafficThreshold)
	p.LatencyThresholdMS = sanitizeThreshold(p.LatencyThresholdMS, maxLatencyThreshold)
	p.Profiles = sanitizeAppearanceProfiles(p.Profiles)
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
