// modules/platform/connections_other.go
// ListConnections stub for systems other than Linux: sockets are not listed there.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

//go:build !linux

package platform

import (
	"context"
	"fmt"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// ListConnections always fails with ErrNotSupported outside Linux.
func ListConnections(ctx context.Context) ([]domain.Connection, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list connections: %w", err)
	}
	return nil, ErrNotSupported
}
