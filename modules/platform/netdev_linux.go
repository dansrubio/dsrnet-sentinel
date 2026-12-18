// modules/platform/netdev_linux.go
// ProcNetDevReader, the NetCounters that parses /proc/net/dev on Linux.
// Used by Detect; depends on modules/domain and the standard library.

//go:build linux

package platform

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const procNetDev = "/proc/net/dev"

// ProcNetDevReader implements NetCounters from the kernel table in /proc/net/dev.
type ProcNetDevReader struct {
	path string
}

// NewProcNetDevReader reads /proc/net/dev.
func NewProcNetDevReader() *ProcNetDevReader {
	return &ProcNetDevReader{path: procNetDev}
}

// NewProcNetDevReaderFromFile reads a file in the format of /proc/net/dev.
// It exists for tests.
func NewProcNetDevReaderFromFile(path string) *ProcNetDevReader {
	return &ProcNetDevReader{path: path}
}

// Read returns the byte counters of every interface, loopback and virtual
// ones included; the caller decides which to ignore.
func (r *ProcNetDevReader) Read(ctx context.Context) (map[string]domain.Counters, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", r.path, err)
	}
	data, err := os.ReadFile(r.path)
	if err != nil {
		return nil, fmt.Errorf("read interface counters: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", r.path, err)
	}
	return parseProcNetDev(string(data))
}

// parseProcNetDev parses the table. The first two lines are headers; each
// other line is "name: rx_bytes rx_packets ... tx_bytes ...", where the
// receive group has 8 columns so tx_bytes is the ninth value.
func parseProcNetDev(content string) (map[string]domain.Counters, error) {
	lines := strings.Split(content, "\n")
	if len(lines) < 2 {
		return nil, fmt.Errorf("parse %s: missing header", procNetDev)
	}
	out := make(map[string]domain.Counters)
	for _, line := range lines[2:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("parse %s: no interface name in %q", procNetDev, line)
		}
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			return nil, fmt.Errorf("parse %s: %d columns for %q, want at least 9",
				procNetDev, len(fields), strings.TrimSpace(name))
		}
		rx, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse %s: rx_bytes of %q: %w", procNetDev, strings.TrimSpace(name), err)
		}
		tx, err := strconv.ParseUint(fields[8], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse %s: tx_bytes of %q: %w", procNetDev, strings.TrimSpace(name), err)
		}
		out[strings.TrimSpace(name)] = domain.Counters{RxBytes: rx, TxBytes: tx}
	}
	return out, nil
}
