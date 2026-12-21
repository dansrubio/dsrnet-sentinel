// modules/platform/sysinfo_test.go
// Tests for KernelRelease: it must always return a non-empty string.
// Used by go test ./modules/platform/...; depends only on the standard library.
package platform

import "testing"

func TestKernelReleaseNonEmpty(t *testing.T) {
	if got := KernelRelease(); got == "" {
		t.Fatal("KernelRelease() returned an empty string")
	}
}
