// modules/alerts/rule.go
// Alert rule types and their validation.
// Used by the alert engine and by modules/cmd/sentineld; depends on modules/domain.

package alerts

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// RuleType identifies the kind of condition a rule watches.
type RuleType string

// Rule types implemented by the engine.
const (
	RuleInternetDown RuleType = "internet_down"
	RuleHighLatency  RuleType = "high_latency"
	RuleDNSFailure   RuleType = "dns_failure"
	RuleDeviceNew    RuleType = "device_new"
)

// Valid reports whether r is a rule type this version implements.
func (r RuleType) Valid() bool {
	switch r {
	case RuleInternetDown, RuleHighLatency, RuleDNSFailure, RuleDeviceNew:
		return true
	}
	return false
}

// String returns the type as written in the configuration, for example "internet_down".
func (r RuleType) String() string { return string(r) }

// Rule is one alert rule. Which fields are used depends on Type:
//
//	internet_down: Target, FailureThreshold
//	dns_failure:   Host, FailureThreshold
//	high_latency:  Target, ThresholdMS, Duration
//	device_new:    no condition fields; fires on device_appeared events
//
// Cooldown is the minimum time between two notifications of the rule; 0 means
// no limit. Notifiers are names that must exist in Options.Notifiers.
type Rule struct {
	Name             string
	Type             RuleType
	Target           string        // internet_down | high_latency
	Host             string        // dns_failure
	FailureThreshold int           // internet_down | dns_failure
	ThresholdMS      int           // high_latency
	Duration         time.Duration // high_latency
	Severity         domain.Severity
	Cooldown         time.Duration
	Notifiers        []string
}

// durationBased reports whether the rule fires after a time, not after a count.
func (r Rule) durationBased() bool { return r.Type == RuleHighLatency }

// Validate checks the rule. The configuration package applies the same checks
// first; this is defense in depth. Errors start with "alerts: rule <name>: ".
func (r Rule) Validate() error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("alerts: rule %s: %s", r.Name, fmt.Sprintf(format, args...))
	}
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("alerts: rule: name is empty")
	}
	if !r.Type.Valid() {
		return fail("unsupported type %q", r.Type)
	}
	switch r.Type {
	case RuleInternetDown:
		if strings.TrimSpace(r.Target) == "" {
			return fail("target is required for %s", r.Type)
		}
		if r.FailureThreshold < 1 {
			return fail("failure threshold %d must be at least 1", r.FailureThreshold)
		}
	case RuleDNSFailure:
		if strings.TrimSpace(r.Host) == "" {
			return fail("host is required for %s", r.Type)
		}
		if r.FailureThreshold < 1 {
			return fail("failure threshold %d must be at least 1", r.FailureThreshold)
		}
	case RuleHighLatency:
		if strings.TrimSpace(r.Target) == "" {
			return fail("target is required for %s", r.Type)
		}
		if r.ThresholdMS < 1 {
			return fail("threshold_ms %d must be at least 1", r.ThresholdMS)
		}
		if r.Duration <= 0 {
			return fail("duration %s must be greater than 0", r.Duration)
		}
	case RuleDeviceNew:
		if r.Target != "" || r.Host != "" || r.FailureThreshold != 0 ||
			r.ThresholdMS != 0 || r.Duration != 0 {
			return fail("device_new rules accept only name, severity, cooldown, notifiers")
		}
		if len(r.Notifiers) == 0 {
			return fail("device_new rules require at least one notifier")
		}
	}
	if !r.Severity.Valid() {
		return fail("invalid severity %q", r.Severity)
	}
	if r.Cooldown < 0 {
		return fail("cooldown %s must not be negative", r.Cooldown)
	}
	for _, n := range r.Notifiers {
		if strings.TrimSpace(n) == "" {
			return fail("empty notifier name")
		}
	}
	return nil
}
