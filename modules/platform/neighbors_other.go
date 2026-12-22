// modules/platform/neighbors_other.go
// ListNeighbors stub for systems other than Linux: the neighbour cache is not read there.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

//go:build !linux

package platform

import (
	"context"
	"fmt"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// ListNeighbors always fails with ErrNotSupported outside Linux.
func ListNeighbors(ctx context.Context) ([]domain.Neighbor, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list neighbors: %w", err)
	}
	return nil, ErrNotSupported
}
