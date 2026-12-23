// modules/app/process_usage.go
// Merges per-process CPU and network samples collected between refreshes.
// Used by sections.go (updateProcesses); depends on modules/domain and the standard library.
package main

import (
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// applyProcessUsage returns a copy of procs with CPUPercent computed from the
// CPU time delta against the previous sample. Processes seen for the first
// time, clock jumps and counters that went backwards keep 0 percent.
func applyProcessUsage(procs []domain.Process, prev map[int]time.Duration, elapsed time.Duration) []domain.Process {
	out := append([]domain.Process(nil), procs...)
	if elapsed <= 0 {
		return out
	}
	secs := elapsed.Seconds()
	for i := range out {
		old, ok := prev[out[i].PID]
		if !ok {
			continue
		}
		delta := out[i].CPUTime - old
		if delta <= 0 {
			continue
		}
		out[i].CPUPercent = delta.Seconds() / secs * 100
	}
	return out
}

// applyProcessNetwork copies per-PID network byte counters into procs.
func applyProcessNetwork(procs []domain.Process, net map[int]uint64) []domain.Process {
	out := append([]domain.Process(nil), procs...)
	for i := range out {
		out[i].NetBytes = net[out[i].PID]
	}
	return out
}

// processCPUStates extracts the CPU time per PID for the next sample.
func processCPUStates(procs []domain.Process) map[int]time.Duration {
	states := make(map[int]time.Duration, len(procs))
	for _, p := range procs {
		states[p.PID] = p.CPUTime
	}
	return states
}
