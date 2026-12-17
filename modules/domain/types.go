// modules/domain/types.go
// Core domain types: Severity, Labels, Metric and Event.
// Used by every module of the project; depends only on the standard library.

// Package domain holds the core types of dsrnet-sentinel. It does no I/O.
package domain

import (
	"strings"
	"time"
)

// Severity classifies the importance of an event.
type Severity string

// Known severities, from least to most important.
const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityError    Severity = "error"
	SeverityCritical Severity = "critical"
)

// String returns the severity as plain text.
func (s Severity) String() string { return string(s) }

// Valid reports whether s is one of the known severities.
func (s Severity) Valid() bool {
	switch s {
	case SeverityInfo, SeverityWarning, SeverityError, SeverityCritical:
		return true
	}
	return false
}

// Labels are key/value dimensions attached to metrics and events.
type Labels map[string]string

// Clone returns an independent copy of l. The result is never nil.
func (l Labels) Clone() Labels {
	out := make(Labels, len(l))
	for k, v := range l {
		out[k] = v
	}
	return out
}

// Get returns the value of key, or "" when it is absent.
func (l Labels) Get(key string) string { return l[key] }

// Equal reports whether both sets hold the same pairs. Nil equals empty.
func (l Labels) Equal(other Labels) bool {
	if len(l) != len(other) {
		return false
	}
	for k, v := range l {
		if o, ok := other[k]; !ok || o != v {
			return false
		}
	}
	return true
}

// Metric is one sample of a time series.
type Metric struct {
	Timestamp time.Time
	Source    string
	Metric    string
	Labels    Labels
	Value     float64
}

// IsValid reports whether the metric has a timestamp, a source and a name.
func (m Metric) IsValid() bool {
	return !m.Timestamp.IsZero() &&
		strings.TrimSpace(m.Source) != "" &&
		strings.TrimSpace(m.Metric) != ""
}

// Event is a discrete occurrence with a start and, once closed, an end.
type Event struct {
	ID        int64
	Type      string
	Severity  Severity
	StartedAt time.Time
	EndedAt   *time.Time
	Labels    Labels
	Payload   map[string]any
}

// IsOpen reports whether the event has not ended yet.
func (e Event) IsOpen() bool { return e.EndedAt == nil }

// Duration returns how long the event lasted, or has lasted until now
// while it is open. It is never negative.
func (e Event) Duration(now time.Time) time.Duration {
	end := now
	if e.EndedAt != nil {
		end = *e.EndedAt
	}
	return max(end.Sub(e.StartedAt), 0)
}

// IsValid reports whether the event has a type, a known severity, a start
// time and, when closed, an end that is not before the start.
func (e Event) IsValid() bool {
	return strings.TrimSpace(e.Type) != "" &&
		e.Severity.Valid() &&
		!e.StartedAt.IsZero() &&
		(e.EndedAt == nil || !e.EndedAt.Before(e.StartedAt))
}
