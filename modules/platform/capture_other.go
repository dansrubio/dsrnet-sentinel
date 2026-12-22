// modules/platform/capture_other.go
// Packet capture stub for systems other than Linux.
// Used by modules/app (Packet Analyzer); depends on modules/platform/capture.go and the standard library.
//go:build !linux

package platform

import (
	"context"
	"fmt"
	"time"
)

// Capture is unavailable outside Linux.
type Capture struct{}

// OpenCapture always fails with ErrNotSupported outside Linux.
func OpenCapture(iface string) (*Capture, error) {
	return nil, fmt.Errorf("capture: %s: %w", iface, ErrNotSupported)
}

// Read always fails with ErrNotSupported outside Linux.
func (c *Capture) Read(ctx context.Context) ([]byte, time.Time, error) {
	if err := ctx.Err(); err != nil {
		return nil, time.Time{}, fmt.Errorf("capture: %w", err)
	}
	return nil, time.Time{}, ErrNotSupported
}

// Close is a no-op outside Linux.
func (c *Capture) Close() error { return nil }
