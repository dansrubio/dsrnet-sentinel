// modules/app/chart_export_test.go
// Pure tests for chart export filenames, sizes and atomic PNG saving.
// Used by go test only; depends only on the standard library.
package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestChartExportHelpers(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 11, 12, 0, time.UTC)
	if got := chartExportName("traffic", now); got != "chart-traffic-20261223-101112.png" {
		t.Errorf("chartExportName = %q", got)
	}
	if got := chartExportKind(" bad/kind! "); got != "badkind" {
		t.Errorf("chartExportKind = %q", got)
	}
	if got := chartExportKind("!!!"); got != "chart" {
		t.Errorf("empty chartExportKind = %q", got)
	}
	if w, h := chartExportSize("latency"); w != 960 || h != 260 {
		t.Errorf("latency size = %dx%d", w, h)
	}
	if w, h := chartExportSize("stats"); w != 960 || h != 340 {
		t.Errorf("stats size = %dx%d", w, h)
	}
	if got := defaultChartExportDir(""); got != "exports" {
		t.Errorf("defaultChartExportDir empty = %q", got)
	}
	if got := defaultChartExportDir("/data"); got != filepath.Join("/data", "exports") {
		t.Errorf("defaultChartExportDir = %q", got)
	}
}

func TestSaveChartPNG(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	now := time.Date(2026, 12, 23, 10, 11, 12, 0, time.UTC)
	path, err := saveChartPNG(dir, "traffic", []byte("\x89PNG\r\n\x1a\nfake"), now)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "chart-traffic-20261223-101112.png"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "\x89PNG\r\n\x1a\nfake" {
		t.Errorf("saved bytes = %q", data)
	}
	if _, err := saveChartPNG(dir, "traffic", nil, now); err == nil {
		t.Error("empty image was accepted")
	}
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := saveChartPNG(file, "traffic", []byte("x"), now); err == nil {
		t.Error("non-directory destination was accepted")
	}
}
