// modules/app/easter.go
// Pure state and easing for the About avatar easter egg and extra theme reveal.
// Used by settings.go and window.go; depends only on the standard library.
package main

import "time"

// avatarUnlockClicks is how many taps on the developer photo unlock extras.
const avatarUnlockClicks = 10

// easterEggState counts avatar taps and reports when a full turn triggers.
type easterEggState struct {
	Clicks int
}

// Click registers one tap and returns the current count and whether the 10th
// tap completed a cycle. The counter wraps to zero after triggering.
func (s *easterEggState) Click() (clicks int, triggered bool) {
	s.Clicks++
	if s.Clicks >= avatarUnlockClicks {
		s.Clicks = 0
		return avatarUnlockClicks, true
	}
	return s.Clicks, false
}

// avatarSpinDuration is how long the About portrait takes for one full turn.
const avatarSpinDuration = 900 * time.Millisecond

// avatarSpinStep returns the angle and whether the spin has finished for the
// given elapsed time since the portrait started turning.
func avatarSpinStep(elapsed time.Duration) (angle float64, done bool) {
	if elapsed <= 0 {
		return 0, false
	}
	progress := elapsed.Seconds() / avatarSpinDuration.Seconds()
	if progress >= 1 {
		return 0, true
	}
	return spinAngle(progress), false
}

// spinAngle returns the rotation in degrees for progress 0..1, easing in and
// out across exactly one full turn.
func spinAngle(progress float64) float64 {
	if progress <= 0 {
		return 0
	}
	if progress >= 1 {
		return 360
	}
	eased := progress * progress * (3 - 2*progress)
	return 360 * eased
}
