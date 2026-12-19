// modules/alerts/notifier.go
// Notifier interface and the JSON shape shared by the stdout and webhook notifiers.
// Used by the alert engine and its notifiers; depends on modules/domain.

package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// Notifier delivers an alert event to the outside world. Implementations must
// be safe for use by one goroutine at a time; the engine never calls Notify
// concurrently.
type Notifier interface {
	Notify(ctx context.Context, event domain.Event) error
}

// message is the JSON document written by the notifiers.
type message struct {
	TS       time.Time       `json:"ts"`
	Type     string          `json:"type"`
	Severity domain.Severity `json:"severity"`
	Labels   domain.Labels   `json:"labels"`
	Payload  map[string]any  `json:"payload"`
}

// encodeEvent returns the JSON of ev as sent at ts. Nil labels and payload are
// written as empty objects.
func encodeEvent(ts time.Time, ev domain.Event) ([]byte, error) {
	m := message{
		TS:       ts.UTC(),
		Type:     ev.Type,
		Severity: ev.Severity,
		Labels:   ev.Labels,
		Payload:  ev.Payload,
	}
	if m.Labels == nil {
		m.Labels = domain.Labels{}
	}
	if m.Payload == nil {
		m.Payload = map[string]any{}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("alerts: encode event: %w", err)
	}
	return b, nil
}
