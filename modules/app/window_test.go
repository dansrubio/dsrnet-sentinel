// modules/app/window_test.go
// Tests for the central refresh schedule, including the minimized-window throttle.
// Depends only on the standard library; no window is opened.
package main

import "testing"

func TestShouldRefresh(t *testing.T) {
	cases := []struct {
		name      string
		tick      int
		refresh   int
		minimized bool
		want      bool
	}{
		{"every second", 1, 1, false, true},
		{"every two seconds off", 3, 2, false, false},
		{"every two seconds on", 4, 2, false, true},
		{"five seconds off", 5, 5, false, true},
		{"zero interval falls back to one", 7, 0, false, true},
		{"minimized skips one second", 9, 1, true, false},
		{"minimized reloads at ten", 10, 1, true, true},
		{"minimized ignores fast interval", 20, 5, true, true},
		{"minimized skips five second interval", 5, 5, true, false},
	}
	for _, tc := range cases {
		if got := shouldRefresh(tc.tick, tc.refresh, tc.minimized); got != tc.want {
			t.Errorf("%s: shouldRefresh(%d, %d, %v) = %v, want %v",
				tc.name, tc.tick, tc.refresh, tc.minimized, got, tc.want)
		}
	}
}
