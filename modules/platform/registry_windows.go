// modules/platform/registry_windows.go
// Detect for Windows.
// Used by modules/cmd; depends on platform_windows.go, stubs.go and the probe implementations.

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
	// Traffic counters return ErrNotSupported until the Windows port phase.
	// The Notifier stays a stub. ServiceMgr reports ErrNotSupported until Phase 12.
	// ARP is wired but unsupported off Linux.
	p := stubProvider(ErrNotSupported, paths, windowsCapabilities())
	p.ServiceMgr = NewLinuxServiceMgr()
	p.ARP = NewLinuxARPScanner()
	p.DeviceInfo = NewDeviceInfoDiscoverer()
	p.NetCounters = NewProcNetDevReader()
	p.ICMP = NewICMPPinger(false) // unprivileged is the safest choice on Windows
	p.DNS = NewSystemDNS()
	p.HTTP = NewHTTPClientProber()
	p.Tracer = NewTracer()
	p.Wifi = NewWifiInspector()
	return p, nil
}
