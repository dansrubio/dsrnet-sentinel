// modules/domain/process.go
// Process, one running process with its memory, CPU, disk, network and sockets.
// Used by modules/platform and modules/app; depends only on the standard library.

package domain

import "time"

// Process describes one process as the host reports it now.
type Process struct {
	PID         int
	Name        string
	State       string // kernel state letter: R, S, D, Z, T, ...
	Threads     int
	RSSBytes    uint64
	CPUTime     time.Duration // user plus system time accumulated by the process
	Connections int           // open socket descriptors; -1 when they are not visible
	DiskBytes   uint64        // bytes read plus written from /proc/<pid>/io
	NetBytes    uint64        // bytes sent plus received on visible TCP sockets
	CPUPercent  float64       // CPU usage since the previous sample, percent
}
