// modules/platform/netdev_other.go
// ProcNetDevReader for systems other than Linux, which reports ErrNotSupported.
// Used by Detect; depends on modules/domain and the standard library.

//go:build !linux

package platform

import (
	"context"
	"fmt"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// ProcNetDevReader implements NetCounters without any data: only Linux has
// /proc/net/dev. Counters for other systems arrive with their port phase.
type ProcNetDevReader struct{}

// NewProcNetDevReader returns a reader whose Read always fails.
func NewProcNetDevReader() *ProcNetDevReader { return &ProcNetDevReader{} }

// Read returns ErrNotSupported.
func (r *ProcNetDevReader) Read(context.Context) (map[string]domain.Counters, error) {
	return nil, fmt.Errorf("read interface counters: %w", ErrNotSupported)
}
