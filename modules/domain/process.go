// modules/domain/process.go
// Process, one running process with its memory, CPU time and open socket count.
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
}
