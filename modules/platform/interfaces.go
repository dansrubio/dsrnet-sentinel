// modules/platform/interfaces.go
// Interfaces for operating system access and their sentinel errors.
// Used by the daemon and the functional modules; depends on modules/domain.

// Package platform is the only place with operating system specific access.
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

// LAN discovery.

// ARPScanner lists the devices reachable through an interface.
type ARPScanner interface {
	Scan(ctx context.Context, iface string) ([]domain.Device, error)
}

// Notifications.

// Notifier shows an event to the user through the host system.
type Notifier interface {
	Send(ctx context.Context, event domain.Event) error
}

// Service management.

// ServiceStatus describes the installed daemon service.
type ServiceStatus struct {
	Installed bool
	Running   bool
	Detail    string
}

// ServiceMgr manages the daemon as a system service.
type ServiceMgr interface {
	Install(ctx context.Context) error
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
