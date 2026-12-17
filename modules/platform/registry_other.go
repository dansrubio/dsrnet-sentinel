// modules/platform/registry_other.go
// Detect for systems other than Linux and Windows.
// Used by modules/cmd; depends on stubs.go.

//go:build !linux && !windows

package platform

import (
	"context"
	"fmt"
)

// Detect returns a Provider of stubs with empty paths.
func Detect(ctx context.Context) (Provider, error) {
	if err := ctx.Err(); err != nil {
		return Provider{}, fmt.Errorf("detect platform: %w", err)
	}
	return stubProvider(ErrNotSupported, staticPaths{}, Capabilities{Platform: "other"}), nil
}
