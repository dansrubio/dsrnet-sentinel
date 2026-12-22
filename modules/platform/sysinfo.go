// modules/platform/sysinfo.go
// System information helpers (kernel release) behind the platform boundary.
// Used by the GUI app (modules/app); depends only on the standard library.

package platform

import "runtime"

// KernelRelease returns the operating system kernel release (for example
// "6.12.4-arch1-1"). On non-Linux platforms it returns the GOOS value.
func KernelRelease() string {
	if release := kernelRelease(); release != "" {
		return release
	}
	return runtime.GOOS
}
