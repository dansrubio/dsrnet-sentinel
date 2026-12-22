// modules/domain/netinfo.go
// InterfaceInfo, the configuration and link state of one network interface.
// Used by modules/platform and modules/dashboard; depends only on the standard library.

package domain

// InterfaceInfo describes a network interface as the host reports it now.
type InterfaceInfo struct {
	Name     string
	Up       bool   // enabled by the administrator
	Running  bool   // the link is operational
	MAC      string // empty when the interface has no hardware address
	MTU      int
	Addrs    []string // IPv4 and IPv6 addresses in CIDR form
	Gateways []string // default gateways, IPv4 before IPv6, ordered by metric
}
