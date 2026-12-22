// modules/platform/stubs.go
// Placeholder implementations and static paths shared by all operating systems.
// Used by the Detect functions of this package; depends on modules/domain.

package platform

import (
	"context"
	"fmt"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// appDir is the directory name of the application under each base directory.
const appDir = "dsrnet-sentinel"

// Each stub implements one interface, other than Paths, by failing with err.
type (
	stubNetCounters struct{ err error }
	stubICMP        struct{ err error }
	stubDNS         struct{ err error }
	stubHTTP        struct{ err error }
	stubTracer      struct{ err error }
	stubARP         struct{ err error }
	stubWifi        struct{ err error }
	stubNotifier    struct{ err error }
	stubServiceMgr  struct{ err error }
)

func (s stubNetCounters) Read(context.Context) (map[string]domain.Counters, error) {
	return nil, fmt.Errorf("read interface counters: %w", s.err)
}

func (s stubICMP) Ping(_ context.Context, host string, _ int) (domain.PingStats, error) {
	return domain.PingStats{}, fmt.Errorf("ping %s: %w", host, s.err)
}

func (s stubDNS) Lookup(_ context.Context, host, _ string) (domain.DNSResult, error) {
	return domain.DNSResult{}, fmt.Errorf("lookup %s: %w", host, s.err)
}

func (s stubHTTP) Probe(_ context.Context, url string) (domain.HTTPResult, error) {
	return domain.HTTPResult{}, fmt.Errorf("probe %s: %w", url, s.err)
}

func (s stubTracer) Trace(_ context.Context, host string, _ int) (domain.TraceResult, error) {
	return domain.TraceResult{}, fmt.Errorf("trace %s: %w", host, s.err)
}

func (s stubARP) Scan(_ context.Context, iface string) ([]domain.Device, error) {
	return nil, fmt.Errorf("scan %s: %w", iface, s.err)
}

func (s stubWifi) Interfaces(context.Context) ([]domain.WifiInterface, error) {
	return nil, fmt.Errorf("wifi interfaces: %w", s.err)
}

func (s stubWifi) Scan(_ context.Context, iface string) ([]domain.WifiNetwork, error) {
	return nil, fmt.Errorf("wifi scan %s: %w", iface, s.err)
}

func (s stubNotifier) Send(context.Context, domain.Event) error {
	return fmt.Errorf("send notification: %w", s.err)
}

func (s stubServiceMgr) Install(context.Context, ServiceSpec) error {
	return fmt.Errorf("install service: %w", s.err)
}

func (s stubServiceMgr) Uninstall(context.Context) error {
	return fmt.Errorf("uninstall service: %w", s.err)
}

func (s stubServiceMgr) Status(context.Context) (ServiceStatus, error) {
	return ServiceStatus{}, fmt.Errorf("service status: %w", s.err)
}

// stubProvider returns a Provider whose features all fail with err.
func stubProvider(err error, paths Paths, caps Capabilities) Provider {
	return Provider{
		NetCounters: stubNetCounters{err},
		ICMP:        stubICMP{err},
		DNS:         stubDNS{err},
		HTTP:        stubHTTP{err},
		Tracer:      stubTracer{err},
		ARP:         stubARP{err},
		Wifi:        stubWifi{err},
		Notifier:    stubNotifier{err},
		ServiceMgr:  stubServiceMgr{err},
		Paths:       paths,
		Caps:        caps,
	}
}

// staticPaths implements Paths with directories resolved by Detect.
type staticPaths struct{ config, data, cache string }

func (p staticPaths) ConfigDir() string { return p.config }
func (p staticPaths) DataDir() string   { return p.data }
func (p staticPaths) CacheDir() string  { return p.cache }
