// modules/domain/validate_test.go
// Tests for the Metric and Event constructors.
// Run by developers and CI; depends on modules/domain.

package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNewMetricErrors(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name           string
		ts             time.Time
		source, metric string
		want           error
	}{
		{"empty source", now, "  ", "rx", ErrEmptySource},
		{"empty metric", now, "netdev", "", ErrEmptyMetric},
		{"zero timestamp", time.Time{}, "netdev", "rx", ErrZeroTimestamp},
		{"far future", now.Add(time.Hour), "netdev", "rx", ErrFutureTimestamp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewMetric(tt.ts, tt.source, tt.metric, nil, 1); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewMetric(t *testing.T) {
	ts := time.Now().Add(30 * time.Second).In(time.FixedZone("x", 3600))
	m, err := NewMetric(ts, " netdev ", " rx ", nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if m.Source != "netdev" || m.Metric != "rx" || m.Value != 2 || m.Labels == nil {
		t.Errorf("unexpected metric: %+v", m)
	}
	if m.Timestamp.Location() != time.UTC || !m.Timestamp.Equal(ts) {
		t.Errorf("timestamp = %v, want %v in UTC", m.Timestamp, ts)
	}
}

func TestNewEventErrors(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name  string
		typ   string
		sev   Severity
		start time.Time
		want  error
	}{
		{"empty type", " ", SeverityInfo, now, ErrEmptyEventType},
		{"invalid severity", "link", "fatal", now, ErrInvalidSeverity},
		{"zero start", "link", SeverityInfo, time.Time{}, ErrZeroTimestamp},
		{"far future", "link", SeverityInfo, now.Add(time.Hour), ErrFutureTimestamp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewEvent(tt.typ, tt.sev, tt.start, nil, nil); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewEvent(t *testing.T) {
	e, err := NewEvent("link", SeverityWarning, time.Now(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !e.IsOpen() || e.Labels == nil || e.Payload == nil || e.StartedAt.Location() != time.UTC {
		t.Errorf("unexpected event: %+v", e)
	}
}

func TestConstructorsCopyMaps(t *testing.T) {
	labels := Labels{"a": "1"}
	payload := map[string]any{"b": 2}
	e, err := NewEvent("link", SeverityInfo, time.Now(), labels, payload)
	if err != nil {
		t.Fatal(err)
	}
	labels["a"], payload["b"] = "changed", 3
	if e.Labels["a"] != "1" || e.Payload["b"] != 2 {
		t.Errorf("event shares maps with the caller: %+v", e)
	}
}
