// modules/domain/types_test.go
// Tests for Severity, Labels, Metric and Event.
// Run by developers and CI; depends on modules/domain.

package domain

import (
	"testing"
	"time"
)

func TestSeverity(t *testing.T) {
	for _, s := range []Severity{SeverityInfo, SeverityWarning, SeverityError, SeverityCritical} {
		if !s.Valid() || s.String() != string(s) {
			t.Errorf("severity %q: Valid=%v String=%q", s, s.Valid(), s.String())
		}
	}
	for _, s := range []Severity{"", "INFO", "debug"} {
		if s.Valid() {
			t.Errorf("severity %q must be invalid", s)
		}
	}
}

func TestLabels(t *testing.T) {
	original := Labels{"iface": "eth0"}
	clone := original.Clone()
	clone["iface"] = "wlan0"
	if original.Get("iface") != "eth0" || original.Get("missing") != "" {
		t.Errorf("unexpected original: %v", original)
	}
	if Labels(nil).Clone() == nil {
		t.Error("Clone of nil must not be nil")
	}

	tests := []struct {
		a, b Labels
		want bool
	}{
		{nil, Labels{}, true},
		{Labels{"a": "1"}, Labels{"a": "1"}, true},
		{Labels{"a": "1"}, Labels{"a": "2"}, false},
		{Labels{"a": ""}, Labels{"b": ""}, false},
		{Labels{"a": "1"}, nil, false},
	}
	for _, tt := range tests {
		if got := tt.a.Equal(tt.b); got != tt.want {
			t.Errorf("%v.Equal(%v) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestEventOpenAndDuration(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	early := start.Add(-time.Hour)

	open := Event{StartedAt: start}
	closed := Event{StartedAt: start, EndedAt: &end}
	if !open.IsOpen() || closed.IsOpen() {
		t.Error("unexpected IsOpen result")
	}

	tests := []struct {
		name  string
		event Event
		now   time.Time
		want  time.Duration
	}{
		{"open", open, start.Add(time.Minute), time.Minute},
		{"closed ignores now", closed, start.Add(5 * time.Hour), time.Hour},
		{"open before start", open, early, 0},
		{"end before start", Event{StartedAt: start, EndedAt: &early}, end, 0},
	}
	for _, tt := range tests {
		if got := tt.event.Duration(tt.now); got != tt.want {
			t.Errorf("%s: Duration = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIsValid(t *testing.T) {
	ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	before := ts.Add(-time.Second)

	if !(Metric{Timestamp: ts, Source: "s", Metric: "m"}).IsValid() {
		t.Error("metric must be valid")
	}
	for _, m := range []Metric{{Source: "s", Metric: "m"}, {Timestamp: ts, Metric: "m"}, {Timestamp: ts, Source: "s"}} {
		if m.IsValid() {
			t.Errorf("metric %+v must be invalid", m)
		}
	}

	valid := Event{Type: "link", Severity: SeverityInfo, StartedAt: ts}
	if !valid.IsValid() {
		t.Error("event must be valid")
	}
	valid.EndedAt = &before
	if valid.IsValid() {
		t.Error("event ending before its start must be invalid")
	}
}
