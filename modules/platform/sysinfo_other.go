// modules/platform/sysinfo_other.go
// Kernel release stub for systems other than Linux.
// Used by sysinfo.go (KernelRelease); depends on nothing.

//go:build !linux

package platform

// kernelRelease returns "" so KernelRelease falls back to the GOOS value.
func kernelRelease() string { return "" }
