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
	// Traffic counters return ErrNotSupported; ARP, Notifier and ServiceMgr stay stubs.
	p := stubProvider(ErrNotSupported, staticPaths{}, Capabilities{Platform: "other"})
	p.NetCounters = NewProcNetDevReader()
	p.ICMP = NewICMPPinger(false)
	p.DNS = NewSystemDNS()
	p.HTTP = NewHTTPClientProber()
	return p, nil
}
