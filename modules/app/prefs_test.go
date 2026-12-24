// modules/app/prefs_test.go
// Tests for the GUI preferences file.
// Depends only on the standard library; no window is opened.
package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPrefsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", prefsFile)
	got, err := loadPrefs(path, langEN)
	if err != nil || !reflect.DeepEqual(got, defaultPrefs(langEN)) {
		t.Fatalf("missing file: %+v, %v", got, err)
	}
	want := prefs{
		Language: langES, Theme: "dark-green", RefreshSecs: 10, AutoRefresh: false,
		Compact: true, ReduceMotion: true, StartPaused: true, ChartFill: false,
		TrafficThresholdMib: 5.5, LatencyThresholdMS: 80,
		Profiles: []appearanceProfile{
			{Name: "Noche", Theme: "dark-blue", Compact: true, ChartFill: true},
		},
	}
	if err := want.save(path); err != nil {
		t.Fatal(err)
	}
	if got, err = loadPrefs(path, langEN); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestPrefsAllThemes(t *testing.T) {
	path := filepath.Join(t.TempDir(), prefsFile)
	for _, base := range themeBaseChoices {
		for _, palette := range paletteChoices {
			theme := themeID(base, palette)
			want := prefs{Language: langEN, Theme: theme, RefreshSecs: 2, AutoRefresh: true, ChartFill: true}
			if err := want.save(path); err != nil {
				t.Fatalf("theme %q: save: %v", theme, err)
			}
			got, err := loadPrefs(path, langES)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("theme %q: got %+v, %v; want %+v", theme, got, err, want)
			}
		}
	}
}

func TestPrefsExtras(t *testing.T) {
	path := filepath.Join(t.TempDir(), prefsFile)
	for _, ex := range extraThemes {
		want := prefs{
			Language: langEN, Theme: ex.ID, RefreshSecs: 5, AutoRefresh: true,
			ChartFill: true, ExtrasUnlocked: true, UnlockedThemes: []string{ex.ID},
		}
		if err := want.save(path); err != nil {
			t.Fatalf("extra %q: save: %v", ex.ID, err)
		}
		got, err := loadPrefs(path, langES)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("extra %q: got %+v, %v; want %+v", ex.ID, got, err, want)
		}
	}
}

func TestPrefsInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), prefsFile)
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"language":"fr","theme":"neon","refresh_seconds":0}`)
	if got, err := loadPrefs(path, langES); err != nil || got.Language != langES ||
		got.Theme != "dark-green" || got.RefreshSecs != defaultRefreshSecs || !got.AutoRefresh ||
		!got.ChartFill {
		t.Errorf("bad language/refresh: %+v, %v", got, err)
	}
	write(`{"language":"es","theme":"unknown-theme","refresh_seconds":1,"auto_refresh":true}`)
	if got, err := loadPrefs(path, langES); err != nil || !reflect.DeepEqual(got, defaultPrefs(langES)) {
		t.Errorf("bad theme: %+v, %v", got, err)
	}
	for alias, want := range map[string]string{
		"light": "light-blue", "dark": "dark-blue", "auto": "auto-blue",
		"oled": "oled-gray", "oled-matrix": "dark-green", "forest": "dark-green",
		"sunset": "dark-orange",
	} {
		write(`{"language":"es","theme":"` + alias + `","refresh_seconds":1,"auto_refresh":true}`)
		if got, err := loadPrefs(path, langES); err != nil || got.Theme != want {
			t.Errorf("alias %q: got %+v, %v; want theme %q", alias, got, err, want)
		}
	}
	write("{")
	if got, err := loadPrefs(path, langES); err == nil || !reflect.DeepEqual(got, defaultPrefs(langES)) {
		t.Errorf("bad JSON: %+v, %v", got, err)
	}
}

func TestPrefsThresholdsAndProfilesInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), prefsFile)
	data := `{
		"language":"es","theme":"light-blue","refresh_seconds":1,"auto_refresh":true,
		"traffic_threshold_mib":-4,"latency_threshold_ms":9999999,
		"appearance_profiles":[
			{"name":"  Mi   perfil ","theme":"forest","compact":true},
			{"name":"mi perfil","theme":"dark-blue"},
			{"name":"   ","theme":"dark-blue"}
		]
	}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadPrefs(path, langEN)
	if err != nil {
		t.Fatal(err)
	}
	if got.TrafficThresholdMib != 0 {
		t.Errorf("negative traffic threshold = %v, want 0", got.TrafficThresholdMib)
	}
	if got.LatencyThresholdMS != maxLatencyThreshold {
		t.Errorf("latency threshold = %v, want clamp %v", got.LatencyThresholdMS, maxLatencyThreshold)
	}
	if len(got.Profiles) != 1 || got.Profiles[0].Name != "Mi perfil" ||
		got.Profiles[0].Theme != "dark-green" || !got.Profiles[0].Compact {
		t.Errorf("profiles = %+v", got.Profiles)
	}
}
