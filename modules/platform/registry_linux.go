// modules/platform/registry_linux.go
// Detect for Linux.
// Used by modules/cmd; depends on platform_linux.go and stubs.go.

//go:build linux

package platform

import (
	"context"
	"fmt"
)

// Detect builds the Provider for Linux. A missing capability is not an error;
// it fails only if ctx is done or the user directories cannot be resolved.
func Detect(ctx context.Context) (Provider, error) {
	if err := ctx.Err(); err != nil {
		return Provider{}, fmt.Errorf("detect platform: %w", err)
	}
	paths, err := newLinuxPaths()
	if err != nil {
		return Provider{}, fmt.Errorf("detect platform: %w", err)
	}
	return stubProvider(ErrNotImplemented, paths, linuxCapabilities(currentLinuxHost())), nil
}
