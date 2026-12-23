// modules/platform/processes_linux.go
// ListProcesses, the running processes read from /proc/<pid> on Linux.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

//go:build linux

package platform

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// userHZ is the Linux USER_HZ clock tick used by the CPU times in /proc/<pid>/stat.
const userHZ = 100

// ListProcesses returns the processes whose /proc/<pid>/stat can be read,
// ordered by resident memory (largest first) and then by PID. It needs no
// privileges: processes of other users are returned with Connections -1.
func ListProcesses(ctx context.Context) ([]domain.Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	return listProcesses(ctx, "/proc")
}

// listProcesses scans root, which is /proc in production and a temporary tree
// in tests.
func listProcesses(ctx context.Context, root string) ([]domain.Process, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	pageSize := uint64(os.Getpagesize())
	procs := make([]domain.Process, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("list processes: %w", err)
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		procDir := filepath.Join(root, entry.Name())
		data, err := os.ReadFile(filepath.Join(procDir, "stat"))
		if err != nil {
			continue // the process exited or is not readable
		}
		proc, ok := parseProcStat(string(data))
		if !ok {
			continue
		}
		proc.PID = pid
		proc.RSSBytes *= pageSize
		proc.Connections = countSockets(filepath.Join(procDir, "fd"))
		proc.DiskBytes = readProcIO(filepath.Join(procDir, "io"))
		procs = append(procs, proc)
	}
	slices.SortStableFunc(procs, func(a, b domain.Process) int {
		if c := cmp.Compare(b.RSSBytes, a.RSSBytes); c != 0 {
			return c
		}
		return cmp.Compare(a.PID, b.PID)
	})
	return procs, nil
}

// parseProcStat parses one line of /proc/<pid>/stat. The command name is
// enclosed in parentheses and may itself contain spaces or parentheses, so
// the fields after it are located from the last ')'. RSS stays in pages and
// CPUTime is converted from clock ticks; PID is left for the caller.
func parseProcStat(line string) (domain.Process, bool) {
	open := strings.IndexByte(line, '(')
	closeIdx := strings.LastIndexByte(line, ')')
	if open < 0 || closeIdx <= open {
		return domain.Process{}, false
	}
	rest := strings.Fields(line[closeIdx+1:])
	// rest[0] is field 3 (state); field 14 (utime) is rest[11], field 15
	// (stime) is rest[12], field 20 (num_threads) is rest[17] and field 24
	// (rss) is rest[21].
	if len(rest) < 22 {
		return domain.Process{}, false
	}
	utime, err1 := strconv.ParseUint(rest[11], 10, 64)
	stime, err2 := strconv.ParseUint(rest[12], 10, 64)
	threads, err3 := strconv.Atoi(rest[17])
	rss, err4 := strconv.ParseUint(rest[21], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return domain.Process{}, false
	}
	ticks := utime + stime
	return domain.Process{
		Name:     line[open+1 : closeIdx],
		State:    rest[0],
		Threads:  threads,
		RSSBytes: rss,
		CPUTime:  time.Duration(ticks) * time.Second / userHZ,
	}, true
}

// readProcIO returns the bytes read plus written by a process, or 0 when the
// io file is unavailable (normally another user's process).
func readProcIO(path string) uint64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return parseProcIO(string(data))
}

// parseProcIO sums read_bytes and write_bytes from a /proc/<pid>/io file.
func parseProcIO(text string) uint64 {
	var total uint64
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || (key != "read_bytes" && key != "write_bytes") {
			continue
		}
		if n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64); err == nil {
			total += n
		}
	}
	return total
}

// countSockets counts the socket file descriptors of a process, or returns
// -1 when its fd directory cannot be read.
func countSockets(fdDir string) int {
	fds, err := os.ReadDir(fdDir)
	if err != nil {
		return -1
	}
	count := 0
	for _, fd := range fds {
		link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
		if err != nil {
			continue
		}
		if _, ok := socketInode(link); ok {
			count++
		}
	}
	return count
}
