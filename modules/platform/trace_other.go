// modules/platform/trace_other.go
// Tracer wiring for systems without the Linux traceroute/tracepath backend.
// Used by Detect off Linux; depends on stubs.go and modules/domain.

//go:build !linux

package platform

// NewTracer returns a tracer that reports ErrNotSupported.
func NewTracer() Tracer { return stubTracer{err: ErrNotSupported} }
