// modules/app/gtkui/gtkui_test.go
// Pure tests for chart scale helpers of the GTK binding.
// Used by go test only; depends only on the standard library.
package gtkui

import (
	"math"
	"testing"
)

func TestChartDisplayMax(t *testing.T) {
	cases := []struct {
		name           string
		max, threshold float64
		want           float64
	}{
		{"zero max", 0, 0, 1},
		{"invalid max", math.NaN(), 0, 1},
		{"no threshold", 120, 0, 120},
		{"threshold below max", 120, 50, 120},
		{"threshold above max", 120, 200, 210},
		{"threshold negative", 120, -5, 120},
		{"threshold nan", 120, math.NaN(), 120},
		{"threshold inf", 120, math.Inf(1), 120},
	}
	for _, tc := range cases {
		got := chartDisplayMax(tc.max, tc.threshold)
		if math.IsNaN(got) || math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: chartDisplayMax(%v, %v) = %v, want %v",
				tc.name, tc.max, tc.threshold, got, tc.want)
		}
	}
}
