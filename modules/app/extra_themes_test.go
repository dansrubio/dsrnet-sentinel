// modules/app/extra_themes_test.go
// Tests for redeeming special themes one by one by their typed names.
// Depends only on the standard library; no window is opened.
package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestFindExtraThemeByName(t *testing.T) {
	cases := map[string]string{
		"Matrix":          "extra-matrix",
		"matrix":          "extra-matrix",
		"USA":             "extra-usa",
		"estados unidos":  "extra-usa",
		"Cuba":            "extra-cuba",
		"Comunismo":       "extra-comunismo",
		"communism":       "extra-comunismo",
		"DEXTER":          "extra-dexter",
		"dexter morgan":   "extra-dexter",
		"Money":           "extra-money",
		"dinero":          "extra-money",
		"GTA6":            "extra-gta6",
		"GTA VI":          "extra-gta6",
		"JAPON":           "extra-japon",
		"Japón":           "extra-japon",
		"España":          "extra-espana",
		"espana":          "extra-espana",
		"Toxic":           "extra-toxic",
		"Tóxico":          "extra-toxic",
		"  gta   vi  ":    "extra-gta6",
		"One Piece":       "extra-onepiece",
		"assassins creed": "extra-assassinscreed",
	}
	for name, wantID := range cases {
		ex, ok := findExtraThemeByName(name)
		if !ok || ex.ID != wantID {
			t.Errorf("findExtraThemeByName(%q) = %q, %v; want %q, true", name, ex.ID, ok, wantID)
		}
	}
	for _, name := range []string{"", "   ", "no-existe", "extra-missing"} {
		if ex, ok := findExtraThemeByName(name); ok {
			t.Errorf("findExtraThemeByName(%q) = %q, true; want false", name, ex.ID)
		}
	}
}

func TestUnlockedThemeListOneByOne(t *testing.T) {
	list, added := addUnlockedTheme(nil, "extra-usa")
	if !added || !slices.Equal(list, []string{"extra-usa"}) {
		t.Fatalf("first unlock = %v, %v; want [extra-usa], true", list, added)
	}
	list, added = addUnlockedTheme(list, "extra-usa")
	if added || !slices.Equal(list, []string{"extra-usa"}) {
		t.Fatalf("duplicate unlock = %v, %v; want unchanged, false", list, added)
	}
	list, added = addUnlockedTheme(list, "extra-toxic")
	if !added || !slices.Equal(list, []string{"extra-usa", "extra-toxic"}) {
		t.Fatalf("second unlock = %v, %v; want [extra-usa extra-toxic], true", list, added)
	}
	if _, added := addUnlockedTheme(list, "extra-missing"); added {
		t.Fatal("unknown theme id was unlocked")
	}
	if got := sanitizeUnlockedThemes([]string{"extra-cuba", "extra-missing", "extra-cuba", "extra-money"}); !slices.Equal(got, []string{"extra-cuba", "extra-money"}) {
		t.Errorf("sanitizeUnlockedThemes = %v, want [extra-cuba extra-money]", got)
	}
}

func TestPrefsUnlockedThemesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), prefsFile)
	want := prefs{
		Language: langES, Theme: "dark-green", RefreshSecs: 2, AutoRefresh: true,
		ChartFill: true, ExtrasUnlocked: true, UnlockedThemes: []string{"extra-cuba", "extra-japon"},
	}
	if err := want.save(path); err != nil {
		t.Fatal(err)
	}
	got, err := loadPrefs(path, langEN)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip = %+v, %v; want %+v", got, err, want)
	}
}

func TestPrefsLoadsIndividualUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), prefsFile)
	data := `{"language":"es","theme":"extra-toxic","refresh_seconds":1,"auto_refresh":true}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadPrefs(path, langEN)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ExtrasUnlocked || !slices.Equal(got.UnlockedThemes, []string{"extra-toxic"}) {
		t.Fatalf("unlocked = %v, extras = %v; want only extra-toxic", got.UnlockedThemes, got.ExtrasUnlocked)
	}
	data = `{"language":"es","theme":"extra-gta6","refresh_seconds":1,"auto_refresh":true,"unlocked_themes":["extra-usa","bad"]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = loadPrefs(path, langEN)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"extra-usa", "extra-gta6"}; !slices.Equal(got.UnlockedThemes, want) {
		t.Fatalf("unlocked = %v, want %v", got.UnlockedThemes, want)
	}
}
