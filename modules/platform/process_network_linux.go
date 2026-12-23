// modules/platform/process_network_linux.go
// Lists per-process TCP traffic from ss for the process page charts.
// Used by the GUI app (modules/app); depends on the standard library.
//go:build linux

package platform

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var (
	ssPIDPattern   = regexp.MustCompile(`pid=(\d+)`)
	ssBytesPattern = regexp.MustCompile(`bytes_(?:sent|received):(\d+)`)
)

// ProcessNetworkBytes returns bytes sent plus received by each PID on its
// visible TCP sockets, using the local ss command when available. Missing ss
// or unreadable sockets simply yield no data for those processes.
func ProcessNetworkBytes(ctx context.Context) (map[int]uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := exec.LookPath("ss")
	if err != nil {
		return nil, nil
	}
	out, err := exec.CommandContext(ctx, path, "-tinp").Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, nil
	}
	return parseSSProcessBytes(string(out)), nil
}

// parseSSProcessBytes sums bytes_sent and bytes_received from ss -tinp output
// for each pid= found on a socket entry. Lines without a pid are ignored.
func parseSSProcessBytes(output string) map[int]uint64 {
	out := make(map[int]uint64)
	currentPID := 0
	for _, line := range strings.Split(output, "\n") {
		if m := ssPIDPattern.FindStringSubmatch(line); m != nil {
			if pid, err := strconv.Atoi(m[1]); err == nil {
				currentPID = pid
			}
		}
		if currentPID == 0 {
			continue
		}
		for _, m := range ssBytesPattern.FindAllStringSubmatch(line, -1) {
			if n, err := strconv.ParseUint(m[1], 10, 64); err == nil {
				out[currentPID] += n
			}
		}
	}
	return out
}
