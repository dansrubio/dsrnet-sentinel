// modules/domain/routes.go
// Route, one entry of the host IPv4 or IPv6 routing table.
// Used by modules/platform and modules/app; depends only on the standard library.

package domain

// Route describes a single routing table entry as the kernel reports it.
type Route struct {
	Family      string // "IPv4" or "IPv6"
	Destination string // CIDR, for example "0.0.0.0/0" or "192.168.1.0/24"
	Gateway     string // next hop; empty for on-link routes
	Interface   string
	Metric      uint32
	Reject      bool // the route rejects traffic instead of forwarding it
}
