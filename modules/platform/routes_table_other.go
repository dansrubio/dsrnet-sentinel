// modules/platform/routes_table_other.go
// ListRoutes stub for systems other than Linux: the routing table is not read there.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

//go:build !linux

package platform

import (
	"context"
	"fmt"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// ListRoutes always fails with ErrNotSupported outside Linux.
func ListRoutes(ctx context.Context) ([]domain.Route, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list routes: %w", err)
	}
	return nil, ErrNotSupported
}
