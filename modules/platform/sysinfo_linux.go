// modules/platform/sysinfo_linux.go
// Reads the kernel release with uname(2) on Linux.
// Used by sysinfo.go (KernelRelease); depends only on the standard library syscall package.

//go:build linux

package platform

import (
	"strings"
	"syscall"
)

// kernelRelease returns utsname.release, or "" when uname fails.
func kernelRelease() string {
	var uts syscall.Utsname
	if err := syscall.Uname(&uts); err != nil {
		return ""
	}
	raw := make([]byte, len(uts.Release))
	for i, v := range uts.Release {
		raw[i] = byte(v)
	}
	return strings.TrimRight(string(raw), "\x00")
}
