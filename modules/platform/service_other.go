// modules/platform/service_other.go
// ServiceMgr for systems other than Linux: every operation reports that it is not supported.
// Used by registry_windows.go and registry_other.go; depends only on the standard library.

//go:build !linux

package platform

import (
	"context"
	"fmt"
)

// LinuxServiceMgr is named after the Linux implementation so that every
// Detect can build it. Off Linux it supports nothing; the Windows service
// arrives in Phase 12.
type LinuxServiceMgr struct{}

// NewLinuxServiceMgr returns the service manager of this platform.
func NewLinuxServiceMgr() *LinuxServiceMgr { return &LinuxServiceMgr{} }

var _ ServiceMgr = (*LinuxServiceMgr)(nil)

// Install always fails with ErrNotSupported.
func (m *LinuxServiceMgr) Install(context.Context, ServiceSpec) error {
	return fmt.Errorf("install service: %w: service manager not available on this platform", ErrNotSupported)
}

// Uninstall always fails with ErrNotSupported.
func (m *LinuxServiceMgr) Uninstall(context.Context) error {
	return fmt.Errorf("uninstall service: %w: service manager not available on this platform", ErrNotSupported)
}

// Status reports that there is no service manager; it is not an error.
func (m *LinuxServiceMgr) Status(context.Context) (ServiceStatus, error) {
	return ServiceStatus{Detail: "service manager not available"}, nil
}
