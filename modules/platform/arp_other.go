// modules/platform/arp_other.go
// ARP scanner stub for systems other than Linux: LAN discovery is not supported there.
// Used by the Windows and other Detect wirings; depends on modules/domain only.

//go:build !linux

package platform

import (
	"context"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// LinuxARPScanner is kept under this name on every platform so Detect can wire
// it uniformly; outside Linux it always reports ErrNotSupported.
type LinuxARPScanner struct{}

// NewLinuxARPScanner builds the ARP scanner for this platform.
func NewLinuxARPScanner() *LinuxARPScanner { return &LinuxARPScanner{} }

// Compile-time check that LinuxARPScanner implements ARPScanner.
var _ ARPScanner = (*LinuxARPScanner)(nil)

// Scan always fails with ErrNotSupported outside Linux.
func (s *LinuxARPScanner) Scan(_ context.Context, _ string) ([]domain.Device, error) {
	return nil, ErrNotSupported
}
