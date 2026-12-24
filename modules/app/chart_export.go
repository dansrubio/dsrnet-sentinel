// modules/app/chart_export.go
// Chart export filenames, dimensions and atomic PNG saving for Phase 11.
// Used by sections.go and stats.go; depends only on the standard library.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// defaultChartExportDir is the folder chart images are written to.
func defaultChartExportDir(dataDir string) string {
	return defaultStatsExportDir(dataDir)
}

// chartExportKind normalizes a chart kind into a safe filename slug.
func chartExportKind(kind string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(kind) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "chart"
	}
	return b.String()
}

// chartExportName builds the generated PNG filename of a chart.
func chartExportName(kind string, now time.Time) string {
	return fmt.Sprintf("chart-%s-%s.png", chartExportKind(kind),
		now.UTC().Format("20060102-150405"))
}

// chartExportSize returns the fixed pixel size used for exported images.
func chartExportSize(kind string) (int, int) {
	switch chartExportKind(kind) {
	case "latency":
		return 960, 260
	default:
		return 960, 340
	}
}

// saveChartPNG writes PNG bytes atomically into dir and returns the path.
func saveChartPNG(dir, kind string, data []byte, now time.Time) (string, error) {
	if len(data) == 0 {
		return "", errors.New("empty chart image")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create export folder: %w", err)
	}
	path := filepath.Join(dir, chartExportName(kind, now))
	tmp, err := os.CreateTemp(dir, ".chart-*.png")
	if err != nil {
		return "", fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("write chart image: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("close chart image: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("replace chart image: %w", err)
	}
	return path, nil
}
