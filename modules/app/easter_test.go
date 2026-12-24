// modules/app/easter_test.go
// Tests for the About avatar tap counter and spin easing.
// Depends only on the standard library; no window is opened.
package main

import (
	"testing"
	"time"
)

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

func TestAvatarSpinStep(t *testing.T) {
	if angle, done := avatarSpinStep(-time.Second); angle != 0 || done {
		t.Errorf("negative elapsed = %v, %v; want 0, false", angle, done)
	}
	if angle, done := avatarSpinStep(0); angle != 0 || done {
		t.Errorf("zero elapsed = %v, %v; want 0, false", angle, done)
	}
	half := avatarSpinDuration / 2
	angle, done := avatarSpinStep(half)
	if done || angle <= 0 || angle >= 360 {
		t.Errorf("half elapsed = %v, %v; want angle strictly inside 0..360", angle, done)
	}
	if angle, done := avatarSpinStep(avatarSpinDuration); angle != 0 || !done {
		t.Errorf("full elapsed = %v, %v; want 0, true", angle, done)
	}
	if angle, done := avatarSpinStep(2 * avatarSpinDuration); angle != 0 || !done {
		t.Errorf("past elapsed = %v, %v; want 0, true", angle, done)
	}
	prev := -1.0
	for elapsed := time.Duration(0); elapsed < avatarSpinDuration; elapsed += avatarSpinDuration / 20 {
		angle, done := avatarSpinStep(elapsed)
		if done || angle < prev || angle < 0 || angle >= 360 {
			t.Fatalf("avatarSpinStep(%s) = %v, %v; want monotonic inside 0..360", elapsed, angle, done)
		}
		prev = angle
	}
}
