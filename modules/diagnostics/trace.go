// modules/diagnostics/trace.go
// Interactive route trace wrapper around the platform Tracer.
// Used by the GUI diagnostics page; depends on modules/platform and modules/domain.

package diagnostics

import (
	"context"
	"fmt"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

const defaultMaxHops = 30

// Tracer runs route traces with the platform implementation.
type Tracer struct {
	Tracer platform.Tracer
}

// NewTracer wraps tracer for interactive use.
func NewTracer(tracer platform.Tracer) *Tracer { return &Tracer{Tracer: tracer} }

// Trace follows the route to target up to maxHops hops (30 when <= 0).
func (t *Tracer) Trace(ctx context.Context, target string, maxHops int) (domain.TraceResult, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return domain.TraceResult{}, fmt.Errorf("trace: empty target")
	}
	if strings.ContainsAny(target, " \t\r\n") {
		return domain.TraceResult{}, fmt.Errorf("trace: invalid target %q", target)
	}
	if t == nil || t.Tracer == nil {
		return domain.TraceResult{}, fmt.Errorf("trace %s: %w", target, platform.ErrNotSupported)
	}
	if maxHops <= 0 {
		maxHops = defaultMaxHops
	}
	res, err := t.Tracer.Trace(ctx, target, maxHops)
	if err != nil {
		return res, fmt.Errorf("trace %s: %w", target, err)
	}
	return res, nil
}
