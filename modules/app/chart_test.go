// modules/app/chart_test.go
// Tests for the vertical headroom applied to line-chart scales.
// Used by go test only; depends only on the standard library.
package main

import (
	"math"
	"testing"
)

func TestChartAxisMax(t *testing.T) {
	cases := []struct {
		name string
		peak float64
		want float64
	}{
		{"zero", 0, 1},
		{"negative", -5, 1},
		{"nan", math.NaN(), 1},
		{"positive infinity", math.Inf(1), 1},
		{"negative infinity", math.Inf(-1), 1},
		{"small peak", 0.5, 0.6},
		{"typical peak", 100, 120},
		{"fractional peak", 12.5, 15},
		{"maximum finite", math.MaxFloat64, math.MaxFloat64},
	}
	for _, tc := range cases {
		got := chartAxisMax(tc.peak)
		if math.IsNaN(got) || math.IsInf(got, 0) {
			t.Errorf("%s: chartAxisMax(%v) = %v, want finite", tc.name, tc.peak, got)
			continue
		}
		if tc.name == "maximum finite" {
			if got <= 0 || got > math.MaxFloat64 {
				t.Errorf("%s: chartAxisMax(%v) = %v", tc.name, tc.peak, got)
			}
			continue
		}
		if math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: chartAxisMax(%v) = %v, want %v", tc.name, tc.peak, got, tc.want)
		}
		if tc.peak > 0 && !math.IsInf(tc.peak, 0) && !(tc.want > tc.peak) {
			t.Errorf("%s: ceiling %v leaves no headroom above peak %v", tc.name, got, tc.peak)
		}
	}
}
