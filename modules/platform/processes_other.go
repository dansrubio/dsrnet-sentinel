// modules/platform/processes_other.go
// ListProcesses stub for systems other than Linux: processes are not listed there.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

//go:build !linux

package platform

import (
	"context"
	"fmt"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// ListProcesses always fails with ErrNotSupported outside Linux.
func ListProcesses(ctx context.Context) ([]domain.Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	return nil, ErrNotSupported
}
