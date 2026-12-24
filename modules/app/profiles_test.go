// modules/app/profiles_test.go
// Pure tests for appearance profiles and chart-threshold input parsing.
// Used by go test only; depends only on the standard library.
package main

import (
	"math"
	"strings"
	"testing"
)

func TestAppearanceProfiles(t *testing.T) {
	list := []appearanceProfile{
		{Name: "  Mi   perfil ", Theme: "forest", Compact: true, ChartFill: true},
		{Name: "mi perfil", Theme: "light-blue"},
		{Name: "   ", Theme: "dark-blue"},
		{Name: "Otro", Theme: "bad-theme", ReduceMotion: true},
	}
	got := sanitizeAppearanceProfiles(list)
	if len(got) != 2 {
		t.Fatalf("sanitized = %+v, want 2 profiles", got)
	}
	if got[0].Name != "Mi perfil" || got[0].Theme != "dark-green" || !got[0].Compact {
		t.Errorf("first profile = %+v", got[0])
	}
	if got[1].Name != "Otro" || got[1].Theme != defaultThemeID || !got[1].ReduceMotion {
		t.Errorf("second profile = %+v", got[1])
	}
	updated := upsertAppearanceProfile(got, appearanceProfile{
		Name: "MI PERFIL", Theme: "oled-gray", ReduceMotion: true,
	})
	if len(updated) != 2 || updated[0].Theme != "oled-gray" || !updated[0].ReduceMotion {
		t.Errorf("upsert replace = %+v", updated)
	}
	if len(updated) != 2 || updated[0].Name != "MI PERFIL" {
		t.Errorf("upsert did not keep the requested name: %+v", updated)
	}
	removed := removeAppearanceProfile(updated, "mi perfil")
	if len(removed) != 1 || removed[0].Name != "Otro" {
		t.Errorf("remove = %+v", removed)
	}
}

func TestAppearanceProfilesCap(t *testing.T) {
	list := make([]appearanceProfile, 0, maxAppearanceProfiles+3)
	for i := 0; i < maxAppearanceProfiles+3; i++ {
		list = upsertAppearanceProfile(list, appearanceProfile{
			Name:  string(rune('A'+i%26)) + string(rune('a'+i/26)),
			Theme: "light-blue",
		})
	}
	if len(list) != maxAppearanceProfiles {
		t.Fatalf("profile list length = %d, want %d", len(list), maxAppearanceProfiles)
	}
	long := normalizeProfileName(strings.Repeat("a", maxProfileNameRunes+10))
	if len([]rune(long)) != maxProfileNameRunes {
		t.Errorf("normalized long name has %d runes, want %d", len([]rune(long)), maxProfileNameRunes)
	}
}

func TestThresholdHelpers(t *testing.T) {
	if got := sanitizeThreshold(-1, 100); got != 0 {
		t.Errorf("negative threshold = %v, want 0", got)
	}
	if got := sanitizeThreshold(500, 100); got != 100 {
		t.Errorf("high threshold = %v, want 100", got)
	}
	if got := sanitizeThreshold(math.NaN(), 100); got != 0 {
		t.Errorf("NaN threshold = %v, want 0", got)
	}
	cases := []struct {
		input string
		max   float64
		want  float64
		ok    bool
	}{
		{"", 100, 0, true},
		{"0", 100, 0, true},
		{"12.5", 100, 12.5, true},
		{"12,5", 100, 12.5, true},
		{"250", 100, 100, true},
		{"-3", 100, 0, false},
		{"abc", 100, 0, false},
	}
	for _, tc := range cases {
		got, ok := parseThresholdInput(tc.input, tc.max)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseThresholdInput(%q, %v) = %v, %v; want %v, %v",
				tc.input, tc.max, got, ok, tc.want, tc.ok)
		}
	}
	if got := formatThresholdInput(12.5); got != "12.5" {
		t.Errorf("formatThresholdInput(12.5) = %q", got)
	}
	if got := formatThresholdInput(0); got != "0" {
		t.Errorf("formatThresholdInput(0) = %q", got)
	}
}
