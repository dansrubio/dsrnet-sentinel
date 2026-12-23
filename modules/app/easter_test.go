// modules/app/easter_test.go
// Tests for the About avatar tap counter and spin easing.
// Depends only on the standard library; no window is opened.
package main

import "testing"

func TestEasterEggClicks(t *testing.T) {
	var state easterEggState
	for i := 1; i < avatarUnlockClicks; i++ {
		clicks, triggered := state.Click()
		if clicks != i || triggered {
			t.Fatalf("tap %d = %d, %v; want %d, false", i, clicks, triggered, i)
		}
	}
	clicks, triggered := state.Click()
	if clicks != avatarUnlockClicks || !triggered {
		t.Fatalf("tenth tap = %d, %v; want %d, true", clicks, triggered, avatarUnlockClicks)
	}
	if state.Clicks != 0 {
		t.Errorf("counter after trigger = %d, want 0", state.Clicks)
	}
	if clicks, triggered := state.Click(); clicks != 1 || triggered {
		t.Errorf("tap after trigger = %d, %v; want 1, false", clicks, triggered)
	}
}

func TestSpinAngle(t *testing.T) {
	if got := spinAngle(-1); got != 0 {
		t.Errorf("spinAngle(-1) = %v, want 0", got)
	}
	if got := spinAngle(0); got != 0 {
		t.Errorf("spinAngle(0) = %v, want 0", got)
	}
	if got := spinAngle(1); got != 360 {
		t.Errorf("spinAngle(1) = %v, want 360", got)
	}
	prev := -1.0
	for i := 0; i <= 100; i++ {
		got := spinAngle(float64(i) / 100)
		if got < prev || got < 0 || got > 360 {
			t.Fatalf("spinAngle(%v) = %v, want monotonic within 0..360", i, got)
		}
		prev = got
	}
}
