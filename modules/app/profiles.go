// modules/app/profiles.go
// Appearance profiles and configurable chart-threshold helpers for Phase 11.
// Used by prefs.go, settings.go and sections.go; depends only on the standard library.
package main

import (
	"math"
	"strconv"
	"strings"
)

const (
	maxAppearanceProfiles = 20
	maxProfileNameRunes   = 40
	maxTrafficThreshold   = 100000 // MiB/s, a very generous ceiling
	maxLatencyThreshold   = 600000 // ms, ten minutes
)

// appearanceProfile stores one named combination of theme and interface
// options. Built-in profiles are defined by builtinProfilePresets; user
// profiles are persisted in gui.json.
type appearanceProfile struct {
	Name         string `json:"name"`
	Theme        string `json:"theme"`
	Compact      bool   `json:"compact"`
	ReduceMotion bool   `json:"reduce_motion"`
	ChartFill    bool   `json:"chart_fill"`
}

// builtinProfilePresets are the ready-made appearance combinations shown in
// Settings. NameKey is translated in the current language.
var builtinProfilePresets = []struct {
	NameKey                          string
	Theme                            string
	Compact, ReduceMotion, ChartFill bool
}{
	{"profile.default", defaultThemeID, false, false, true},
	{"profile.lightCompact", themeID("light", "blue"), true, false, true},
	{"profile.darkCompact", themeID("dark", "blue"), true, false, true},
	{"profile.oledFocus", themeID("oled", "blue"), false, true, false},
}

// builtinProfile builds the resolved profile of a preset in the given language.
func builtinProfile(l lang, preset int) appearanceProfile {
	p := builtinProfilePresets[preset]
	return appearanceProfile{
		Name: l.t(p.NameKey), Theme: p.Theme,
		Compact: p.Compact, ReduceMotion: p.ReduceMotion, ChartFill: p.ChartFill,
	}
}

// normalizeProfileName trims and collapses whitespace and caps the length.
func normalizeProfileName(name string) string {
	clean := strings.Join(strings.Fields(name), " ")
	runes := []rune(clean)
	if len(runes) > maxProfileNameRunes {
		clean = string(runes[:maxProfileNameRunes])
	}
	return clean
}

// sanitizeAppearanceProfiles validates stored profiles: names are normalized,
// themes canonicalized, duplicates removed and the list capped.
func sanitizeAppearanceProfiles(in []appearanceProfile) []appearanceProfile {
	if len(in) == 0 {
		return nil
	}
	out := make([]appearanceProfile, 0, min(len(in), maxAppearanceProfiles))
	for _, p := range in {
		p.Name = normalizeProfileName(p.Name)
		if p.Name == "" {
			continue
		}
		duplicate := false
		for _, existing := range out {
			if strings.EqualFold(existing.Name, p.Name) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		p.Theme = normalizeThemeID(p.Theme)
		out = append(out, p)
		if len(out) >= maxAppearanceProfiles {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// upsertAppearanceProfile adds or replaces a custom profile, keeping the list
// bounded and sanitized.
func upsertAppearanceProfile(list []appearanceProfile, p appearanceProfile) []appearanceProfile {
	p.Name = normalizeProfileName(p.Name)
	if p.Name == "" {
		return sanitizeAppearanceProfiles(list)
	}
	p.Theme = normalizeThemeID(p.Theme)
	clean := sanitizeAppearanceProfiles(list)
	for i := range clean {
		if strings.EqualFold(clean[i].Name, p.Name) {
			clean[i] = p
			return clean
		}
	}
	if len(clean) >= maxAppearanceProfiles {
		clean = clean[1:]
	}
	return append(clean, p)
}

// removeAppearanceProfile deletes the named profile, ignoring case.
func removeAppearanceProfile(list []appearanceProfile, name string) []appearanceProfile {
	name = normalizeProfileName(name)
	out := make([]appearanceProfile, 0, len(list))
	for _, p := range list {
		if p.Name != "" && strings.EqualFold(normalizeProfileName(p.Name), name) {
			continue
		}
		out = append(out, p)
	}
	return sanitizeAppearanceProfiles(out)
}

// sanitizeThreshold clamps a chart threshold to a valid non-negative range.
func sanitizeThreshold(v, max float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	if max > 0 && v > max {
		return max
	}
	return v
}

// parseThresholdInput parses a settings entry. An empty field or 0 disables
// the threshold; negative, malformed and non-finite values are rejected.
func parseThresholdInput(text string, max float64) (float64, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(text, ",", "."))
	if s == "" {
		return 0, true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	if v == 0 {
		return 0, true
	}
	if max > 0 && v > max {
		return max, true
	}
	return v, true
}

// formatThresholdInput renders a stored threshold for the settings entry.
func formatThresholdInput(v float64) string {
	v = sanitizeThreshold(v, 0)
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
