// modules/platform/registry_windows.go
// Detect for Windows.
// Used by modules/cmd; depends on platform_windows.go and stubs.go.

//go:build windows

package platform

import (
	"context"
	"fmt"
)

// Detect builds the Provider for Windows. It fails only if ctx is done or the
// user directories cannot be resolved.
func Detect(ctx context.Context) (Provider, error) {
	if err := ctx.Err(); err != nil {
		return Provider{}, fmt.Errorf("detect platform: %w", err)
	}
	paths, err := newWindowsPaths()
	if err != nil {
		return Provider{}, fmt.Errorf("detect platform: %w", err)
	}
	return stubProvider(ErrNotSupported, paths, windowsCapabilities()), nil
}
