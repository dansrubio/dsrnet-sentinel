// modules/platform/sysinfo.go
// System information helpers (kernel release) behind the platform boundary.
// Used by the GUI app (modules/app); depends only on the standard library syscall package (Linux).
package platform

import (
	"runtime"
	"strings"
	"syscall"
)

// KernelRelease returns the operating system kernel release (for example
// "6.12.4-arch1-1"). On non-Linux platforms it returns the GOOS value.
func KernelRelease() string {
	if runtime.GOOS != "linux" {
		return runtime.GOOS
	}
	var uts syscall.Utsname
	if err := syscall.Uname(&uts); err != nil {
		return runtime.GOOS
	}
	raw := make([]byte, len(uts.Release))
	for i, v := range uts.Release {
		raw[i] = byte(v)
	}
	return strings.TrimRight(string(raw), "\x00")
}
