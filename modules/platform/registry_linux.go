// modules/platform/registry_linux.go
// Detect for Linux.
// Used by modules/cmd; depends on platform_linux.go, stubs.go and the probe implementations.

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
	caps := linuxCapabilities(currentLinuxHost())

	// Notifier and ServiceMgr stay stubs until phases 5 and 11.
	p := stubProvider(ErrNotImplemented, paths, caps)
	p.ARP = NewLinuxARPScanner()
	p.NetCounters = NewProcNetDevReader()
	p.ICMP = NewICMPPinger(caps.ICMPRaw)
	p.DNS = NewSystemDNS()
	p.HTTP = NewHTTPClientProber()
	return p, nil
}
