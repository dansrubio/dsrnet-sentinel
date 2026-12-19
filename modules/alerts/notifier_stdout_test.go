// modules/alerts/notifier_stdout_test.go
// Tests for the stdout notifier.
// Used by go test; depends on modules/domain.

package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

type decoded struct {
	TS       string            `json:"ts"`
	Type     string            `json:"type"`
	Severity string            `json:"severity"`
	Labels   map[string]string `json:"labels"`
	Payload  map[string]any    `json:"payload"`
}

func TestStdoutNotifierWritesOneJSONLine(t *testing.T) {
	var buf bytes.Buffer
	n := NewStdoutNotifier(&buf)
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	n.clock = func() time.Time { return now }

	ev := domain.Event{
		ID:       7,
		Type:     "internet_down",
		Severity: domain.SeverityCritical,
		Labels:   domain.Labels{"rule": "wan", "target": "1.1.1.1"},
		Payload:  map[string]any{"rule": "wan", "threshold": 3, "observed": 4.5},
	}
	if err := n.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}

	out := buf.String()
	if !strings.HasSuffix(out, "}\n") || strings.Count(out, "\n") != 1 {
		t.Fatalf("output = %q, want exactly one line ending in a newline", out)
	}
	var got decoded
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if got.TS != "2026-03-04T05:06:07Z" || got.Type != "internet_down" || got.Severity != "critical" {
		t.Errorf("decoded = %+v", got)
	}
	if got.Labels["target"] != "1.1.1.1" || got.Payload["threshold"] != float64(3) || got.Payload["observed"] != 4.5 {
		t.Errorf("labels/payload = %+v / %+v", got.Labels, got.Payload)
	}
}

func TestStdoutNotifierAcceptsZeroEvent(t *testing.T) {
	var buf bytes.Buffer
	if err := NewStdoutNotifier(&buf).Notify(context.Background(), domain.Event{}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	var got decoded
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output %q is not JSON: %v", buf.String(), err)
	}
	if got.Labels == nil || got.Payload == nil {
		t.Errorf("labels and payload must be empty objects, got %+v", got)
	}
}

func TestStdoutNotifierErrors(t *testing.T) {
	if err := NewStdoutNotifier(nil).Notify(context.Background(), domain.Event{}); err == nil {
		t.Error("nil writer: want an error")
	}
	var nilNotifier *StdoutNotifier
	if err := nilNotifier.Notify(context.Background(), domain.Event{}); err == nil {
		t.Error("nil notifier: want an error")
	}
	if err := NewStdoutNotifier(failWriter{}).Notify(context.Background(), domain.Event{}); err == nil {
		t.Error("failing writer: want an error")
	}
	bad := domain.Event{Payload: map[string]any{"c": make(chan int)}}
	if err := NewStdoutNotifier(&bytes.Buffer{}).Notify(context.Background(), bad); err == nil {
		t.Error("unencodable payload: want an error")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }
