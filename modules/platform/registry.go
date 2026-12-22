// modules/platform/registry.go
// Provider, the set of platform dependencies returned by Detect.
// Used by modules/cmd to wire the daemon; depends on the interfaces of this package.

package platform

import (
	"errors"
	"fmt"
)

// Provider holds the platform dependencies of the daemon. NetCounters and
// Paths are required; ICMP, DNS, HTTP, Tracer, ARP, DeviceInfo, Wifi, Notifier
// and ServiceMgr are optional.
//
// Detect, defined once per operating system, is the way to build one.
type Provider struct {
	NetCounters NetCounters
	ICMP        ICMPSender
	DNS         DNSResolver
	HTTP        HTTPProber
	Tracer      Tracer
	ARP         ARPScanner
	DeviceInfo  DeviceInfoDiscoverer
	Wifi        WifiInspector
	Notifier    Notifier
	ServiceMgr  ServiceMgr
	Paths       Paths
	Caps        Capabilities
}

// Validate returns an error for each required field that is nil.
func (p Provider) Validate() error {
	var errs []error
	if p.NetCounters == nil {
		errs = append(errs, errors.New("NetCounters is nil"))
	}
	if p.Paths == nil {
		errs = append(errs, errors.New("Paths is nil"))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("invalid provider: %w", err)
	}
	return nil
}
