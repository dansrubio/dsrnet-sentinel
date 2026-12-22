// modules/domain/connections.go
// Connection, one TCP or UDP socket of the host as the kernel reports it now.
// Used by modules/platform and modules/app; depends only on the standard library.

package domain

// Connection describes one open socket of the host.
type Connection struct {
	Protocol   string // "tcp", "tcp6", "udp" or "udp6"
	LocalIP    string
	LocalPort  int
	RemoteIP   string
	RemotePort int
	State      string // LISTEN, ESTABLISHED, UNCONN, ... as the kernel names it
	UID        uint32
	Inode      uint64
	PID        int    // 0 when the owner process is not visible
	Process    string // executable name (comm), empty when unknown
}
