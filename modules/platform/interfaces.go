// modules/platform/interfaces.go
// Interfaces for operating system access and their sentinel errors.
// Used by the daemon and the functional modules; depends on modules/domain.

// Package platform is the only place with operating system specific access.
//
// Service installation takes a ServiceSpec. When ServiceSpec.UnitContent is not
// empty, ServiceMgr.Install writes it verbatim as the unit file and skips the
// built-in template (RenderSystemdUnit); every other field of the spec is then
// ignored, except Name, which still decides the unit file name.
package platform

import (
	"context"
	"errors"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// Errors returned by implementations. Compare them with errors.Is.
var (
	// ErrNotImplemented marks a feature planned for a later phase.
	ErrNotImplemented = errors.New("not implemented")
	// ErrNotSupported marks a feature the host system does not offer.
	ErrNotSupported = errors.New("not supported")
	// ErrWifiPermission means scanning needs CAP_NET_ADMIN or NetworkManager rights.
	ErrWifiPermission = errors.New("wifi: permission denied")
	// ErrWifiDown means the wireless interface is not up.
	ErrWifiDown = errors.New("wifi: interface is down")
)

// Traffic counters.

// NetCounters reads the byte counters of every interface, keyed by name.
type NetCounters interface {
	Read(ctx context.Context) (map[string]domain.Counters, error)
}

// ICMP.

// ICMPSender pings a host count times.
type ICMPSender interface {
	Ping(ctx context.Context, host string, count int) (domain.PingStats, error)
}

// DNS.

// DNSResolver resolves host through resolver, or through the system resolver
// when resolver is empty.
type DNSResolver interface {
	Lookup(ctx context.Context, host, resolver string) (domain.DNSResult, error)
}

// HTTP.

// HTTPProber checks that url answers.
type HTTPProber interface {
	Probe(ctx context.Context, url string) (domain.HTTPResult, error)
}

// Trace.

// Tracer follows the network route to a host, up to maxHops hops.
type Tracer interface {
	Trace(ctx context.Context, host string, maxHops int) (domain.TraceResult, error)
}

// LAN discovery.

// ARPScanner lists the devices reachable through an interface.
type ARPScanner interface {
	Scan(ctx context.Context, iface string) ([]domain.Device, error)
}

// DeviceInfo is descriptive metadata a LAN device advertises about itself.
type DeviceInfo struct {
	Model string
}

// Wi-Fi.

// WifiInspector reads wireless interfaces and scans nearby networks.
type WifiInspector interface {
	Interfaces(ctx context.Context) ([]domain.WifiInterface, error)
	Scan(ctx context.Context, iface string) ([]domain.WifiNetwork, error)
}

// DeviceInfoDiscoverer looks up metadata advertised by LAN devices.
// Discover returns a map keyed by device IP; unknown devices are omitted.
type DeviceInfoDiscoverer interface {
	Discover(ctx context.Context, ips []string) (map[string]DeviceInfo, error)
}

// Notifications.

// Notifier shows an event to the user through the host system.
type Notifier interface {
	Send(ctx context.Context, event domain.Event) error
}

// Service management.

// ServiceSpec describes the service that ServiceMgr.Install sets up. Zero
// values are replaced by the defaults of DefaultServiceSpec when the unit is
// rendered.
type ServiceSpec struct {
	Name        string   // "sentineld"
	Description string   // one line shown by systemctl
	ExecStart   string   // absolute path to the sentineld binary
	Args        []string // e.g. ["--foreground"]
	After       []string // e.g. ["network-online.target"]
	Wants       []string // e.g. ["network-online.target"]
	Restart     string   // "on-failure"
	RestartSec  int      // 5
	WantedBy    string   // "default.target"
	UnitContent string   // if not empty, Install writes it verbatim (used by --print-unit)
}

// ServiceStatus describes the installed daemon service.
type ServiceStatus struct {
	Installed bool
	Enabled   bool
	Running   bool
	Detail    string
}

// ServiceMgr manages the daemon as a system service.
type ServiceMgr interface {
	Install(ctx context.Context, spec ServiceSpec) error
	Uninstall(ctx context.Context) error
	Status(ctx context.Context) (ServiceStatus, error)
}

// Directories.

// Paths gives the application directories of the current user.
type Paths interface {
	ConfigDir() string
	DataDir() string
	CacheDir() string
}
