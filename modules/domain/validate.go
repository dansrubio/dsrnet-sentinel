// modules/domain/validate.go
// Validating constructors for Metric and Event, and their sentinel errors.
// Used by the modules that create metrics and events; depends only on the standard library.

package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Errors returned by the constructors. Compare them with errors.Is.
var (
	ErrEmptySource     = errors.New("empty source")
	ErrEmptyMetric     = errors.New("empty metric name")
	ErrEmptyEventType  = errors.New("empty event type")
	ErrInvalidSeverity = errors.New("invalid severity")
	ErrZeroTimestamp   = errors.New("zero timestamp")
	ErrFutureTimestamp = errors.New("timestamp in the future")
)

// maxClockSkew is how far ahead of the local clock a timestamp may be.
const maxClockSkew = time.Minute

// NewMetric builds a validated metric. Text fields are trimmed, the timestamp
// is converted to UTC and labels are copied.
func NewMetric(ts time.Time, source, metric string, labels Labels, value float64) (Metric, error) {
	source, metric = strings.TrimSpace(source), strings.TrimSpace(metric)
	if source == "" {
		return Metric{}, fmt.Errorf("new metric: %w", ErrEmptySource)
	}
	if metric == "" {
		return Metric{}, fmt.Errorf("new metric from %q: %w", source, ErrEmptyMetric)
	}
	if err := checkTimestamp(ts); err != nil {
		return Metric{}, fmt.Errorf("new metric %q: %w", metric, err)
	}
	return Metric{
		Timestamp: ts.UTC(),
		Source:    source,
		Metric:    metric,
		Labels:    labels.Clone(),
		Value:     value,
	}, nil
}

// NewEvent builds a validated open event. The type is trimmed, the start time
// is converted to UTC, and labels and payload are copied (the payload only at
// its first level).
func NewEvent(typ string, sev Severity, startedAt time.Time, labels Labels, payload map[string]any) (Event, error) {
	typ = strings.TrimSpace(typ)
	if typ == "" {
		return Event{}, fmt.Errorf("new event: %w", ErrEmptyEventType)
	}
	if !sev.Valid() {
		return Event{}, fmt.Errorf("new event %q with severity %q: %w", typ, sev, ErrInvalidSeverity)
	}
	if err := checkTimestamp(startedAt); err != nil {
		return Event{}, fmt.Errorf("new event %q: %w", typ, err)
	}
	data := make(map[string]any, len(payload))
	for k, v := range payload {
		data[k] = v
	}
	return Event{
		Type:      typ,
		Severity:  sev,
		StartedAt: startedAt.UTC(),
		Labels:    labels.Clone(),
		Payload:   data,
	}, nil
}

func checkTimestamp(ts time.Time) error {
	if ts.IsZero() {
		return ErrZeroTimestamp
	}
	if ts.After(time.Now().Add(maxClockSkew)) {
		return ErrFutureTimestamp
	}
	return nil
}
