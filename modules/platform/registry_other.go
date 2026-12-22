// modules/platform/registry_other.go
// Detect for systems other than Linux and Windows.
// Used by modules/cmd; depends on stubs.go and the probe implementations.

//go:build !linux && !windows

package platform

import (
	"context"
	"fmt"
)

// Detect returns a Provider of stubs with empty paths.
func Detect(ctx context.Context) (Provider, error) {
	if err := ctx.Err(); err != nil {
		return Provider{}, fmt.Errorf("detect platform: %w", err)
	}
	// Traffic counters return ErrNotSupported; the Notifier stays a stub.
	// ServiceMgr reports ErrNotSupported. ARP is wired but unsupported off Linux.
	p := stubProvider(ErrNotSupported, staticPaths{}, Capabilities{Platform: "other"})
	p.ServiceMgr = NewLinuxServiceMgr()
	p.ARP = NewLinuxARPScanner()
	p.DeviceInfo = NewDeviceInfoDiscoverer()
	p.NetCounters = NewProcNetDevReader()
	p.ICMP = NewICMPPinger(false)
	p.DNS = NewSystemDNS()
	p.HTTP = NewHTTPClientProber()
	p.Tracer = NewTracer()
	p.Wifi = NewWifiInspector()
	return p, nil
}
