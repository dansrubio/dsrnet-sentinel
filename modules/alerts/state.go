// modules/alerts/state.go
// Per-rule state of the alert engine.
// Used by engine.go only; depends on modules/domain. It has no lock: the Engine holds one.

package alerts

import (
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// ruleState is what the engine remembers about one rule between batches.
type ruleState struct {
	FailureCount int       // consecutive evaluations in which the condition held
	FirstMetAt   time.Time // duration-based rules: when the condition started to hold
	OpenEventID  int64     // 0 = no open event
	OpenEvent    domain.Event
	LastNotified time.Time // for the cooldown; zero = never notified
}

func newRuleState() *ruleState { return &ruleState{} }

// clearCondition resets the part of the state that tracks the condition.
func (s *ruleState) clearCondition() {
	s.FailureCount = 0
	s.FirstMetAt = time.Time{}
}

// closed forgets the open event and resets the condition. LastNotified is kept
// on purpose, so a rule that flaps cannot notify more often than its cooldown.
func (s *ruleState) closed() {
	s.clearCondition()
	s.OpenEventID = 0
	s.OpenEvent = domain.Event{}
}
