// modules/alerts/notifier_stdout.go
// Notifier that writes each alert as one JSON line to an io.Writer.
// Used by modules/cmd/sentineld; depends on modules/domain.

package alerts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// StdoutNotifier writes {"ts","type","severity","labels","payload"} followed by
// a newline for every event. It is safe for concurrent use.
type StdoutNotifier struct {
	mu    sync.Mutex
	w     io.Writer
	clock func() time.Time
}

// NewStdoutNotifier returns a notifier that writes to w.
func NewStdoutNotifier(w io.Writer) *StdoutNotifier {
	return &StdoutNotifier{w: w, clock: time.Now}
}

// Notify writes ev as one JSON line. It returns an error, and never panics,
// when the writer is nil.
func (n *StdoutNotifier) Notify(_ context.Context, ev domain.Event) error {
	if n == nil || n.w == nil {
		return errors.New("alerts: stdout notifier has no writer")
	}
	b, err := encodeEvent(n.clock(), ev)
	if err != nil {
		return err
	}
	b = append(b, '\n')

	n.mu.Lock()
	defer n.mu.Unlock()
	if _, err := n.w.Write(b); err != nil {
		return fmt.Errorf("alerts: stdout notifier: write: %w", err)
	}
	return nil
}
