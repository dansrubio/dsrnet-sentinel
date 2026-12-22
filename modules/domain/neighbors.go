// modules/domain/neighbors.go
// Neighbor, one ARP or IPv6 neighbor cache entry as reported by the host.
// Used by modules/platform and modules/app; depends only on the standard library.

package domain

// Neighbor describes one resolved or pending layer-2 address for an IP.
type Neighbor struct {
	Family    string // "IPv4" or "IPv6"
	IP        string
	MAC       string // empty when the address is not resolved yet
	Interface string
	State     string // REACHABLE, STALE, DELAY, PROBE, PERMANENT, INCOMPLETE, FAILED, NOARP or NONE
}
