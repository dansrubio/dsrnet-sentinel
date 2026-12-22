// modules/platform/connections_linux.go
// ListConnections, the TCP/UDP sockets read from /proc/net and their owner processes.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

//go:build linux

package platform

import (
	"cmp"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// tcpStates maps the hex state codes of /proc/net/tcp to their kernel names.
var tcpStates = map[string]string{
	"01": "ESTABLISHED",
	"02": "SYN_SENT",
	"03": "SYN_RECV",
	"04": "FIN_WAIT1",
	"05": "FIN_WAIT2",
	"06": "TIME_WAIT",
	"07": "CLOSE",
	"08": "CLOSE_WAIT",
	"09": "LAST_ACK",
	"0A": "LISTEN",
	"0B": "CLOSING",
	"0C": "NEW_SYN_RECV",
}

// procTables are the kernel socket tables read by ListConnections.
var procTables = []struct{ protocol, file string }{
	{"tcp", "tcp"},
	{"tcp6", "tcp6"},
	{"udp", "udp"},
	{"udp6", "udp6"},
}

// socketOwner is the process that holds a socket inode.
type socketOwner struct {
	pid  int
	name string
}

// ListConnections returns the TCP and UDP sockets of the host, with their
// owner process when it is visible. It needs no privileges: processes of
// other users stay without PID and process. The result is ordered by
// protocol, local port, local address, remote address and remote port.
func ListConnections(ctx context.Context) ([]domain.Connection, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list connections: %w", err)
	}
	return listConnections(ctx, "/proc")
}

// listConnections reads the socket tables and the owners under root, which is
// /proc in production and a temporary tree in tests.
func listConnections(ctx context.Context, root string) ([]domain.Connection, error) {
	conns := make([]domain.Connection, 0)
	var firstErr error
	for _, table := range procTables {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("list connections: %w", err)
		}
		data, err := os.ReadFile(filepath.Join(root, "net", table.file))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		conns = append(conns, parseProcNetTable(table.protocol, string(data))...)
	}
	if len(conns) == 0 && firstErr != nil {
		return nil, fmt.Errorf("list connections: %w", firstErr)
	}
	owners := socketOwners(ctx, root)
	for i := range conns {
		if owner, ok := owners[conns[i].Inode]; ok {
			conns[i].PID = owner.pid
			conns[i].Process = owner.name
		}
	}
	sortConnections(conns)
	return conns, nil
}

// parseProcNetTable parses one /proc/net/{tcp,tcp6,udp,udp6} table. The first
// line is the header; each other line is "sl local rem st ... uid ... inode ...".
// Malformed lines are skipped.
func parseProcNetTable(protocol, content string) []domain.Connection {
	ipv6 := strings.HasSuffix(protocol, "6")
	var out []domain.Connection
	for i, line := range strings.Split(content, "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		localIP, localPort, ok := parseProcAddr(f[1], ipv6)
		if !ok {
			continue
		}
		remoteIP, remotePort, ok := parseProcAddr(f[2], ipv6)
		if !ok {
			continue
		}
		uid, err := strconv.ParseUint(f[7], 10, 32)
		if err != nil {
			continue
		}
		inode, err := strconv.ParseUint(f[9], 10, 64)
		if err != nil {
			continue
		}
		out = append(out, domain.Connection{
			Protocol:   protocol,
			LocalIP:    localIP,
			LocalPort:  localPort,
			RemoteIP:   remoteIP,
			RemotePort: remotePort,
			State:      socketState(protocol, f[3]),
			UID:        uint32(uid),
			Inode:      inode,
		})
	}
	return out
}

// socketState translates the hex state code. Unconnected UDP sockets (state
// 07) are reported as UNCONN, as the usual socket tools do.
func socketState(protocol, code string) string {
	code = strings.ToUpper(code)
	if strings.HasPrefix(protocol, "udp") && code == "07" {
		return "UNCONN"
	}
	if name, ok := tcpStates[code]; ok {
		return name
	}
	return "STATE_" + code
}

// parseProcAddr decodes an "address:port" field of /proc/net. Addresses are
// hex in host byte order: 8 digits for IPv4 and 32 for IPv6, in 32-bit words.
func parseProcAddr(field string, ipv6 bool) (string, int, bool) {
	host, portHex, ok := strings.Cut(field, ":")
	if !ok {
		return "", 0, false
	}
	port, err := strconv.ParseUint(portHex, 16, 16)
	if err != nil {
		return "", 0, false
	}
	raw, err := hex.DecodeString(host)
	if err != nil {
		return "", 0, false
	}
	if ipv6 {
		if len(raw) != net.IPv6len {
			return "", 0, false
		}
		for i := 0; i < len(raw); i += 4 {
			raw[i], raw[i+3] = raw[i+3], raw[i]
			raw[i+1], raw[i+2] = raw[i+2], raw[i+1]
		}
		return net.IP(raw).String(), int(port), true
	}
	if len(raw) != net.IPv4len {
		return "", 0, false
	}
	return net.IPv4(raw[3], raw[2], raw[1], raw[0]).String(), int(port), true
}

// socketOwners scans /proc/<pid>/fd for socket:[inode] links and maps each
// inode to the first process that holds it. Unreadable processes are skipped.
func socketOwners(ctx context.Context, root string) map[uint64]socketOwner {
	owners := make(map[uint64]socketOwner)
	entries, err := os.ReadDir(root)
	if err != nil {
		return owners
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return owners
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		procDir := filepath.Join(root, entry.Name())
		fdDir := filepath.Join(procDir, "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		comm := ""
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			inode, ok := socketInode(link)
			if !ok {
				continue
			}
			if _, seen := owners[inode]; seen {
				continue
			}
			if comm == "" {
				if data, err := os.ReadFile(filepath.Join(procDir, "comm")); err == nil {
					comm = strings.TrimSpace(string(data))
				}
			}
			owners[inode] = socketOwner{pid: pid, name: comm}
		}
	}
	return owners
}

// socketInode extracts the inode of a "socket:[12345]" file descriptor link.
func socketInode(link string) (uint64, bool) {
	rest, ok := strings.CutPrefix(link, "socket:[")
	if !ok {
		return 0, false
	}
	rest, ok = strings.CutSuffix(rest, "]")
	if !ok {
		return 0, false
	}
	inode, err := strconv.ParseUint(rest, 10, 64)
	if err != nil || inode == 0 {
		return 0, false
	}
	return inode, true
}

// sortConnections orders the sockets by protocol, local port, local address,
// remote address, remote port and inode.
func sortConnections(conns []domain.Connection) {
	slices.SortStableFunc(conns, func(a, b domain.Connection) int {
		if c := cmp.Compare(a.Protocol, b.Protocol); c != 0 {
			return c
		}
		if c := cmp.Compare(a.LocalPort, b.LocalPort); c != 0 {
			return c
		}
		if c := cmp.Compare(a.LocalIP, b.LocalIP); c != 0 {
			return c
		}
		if c := cmp.Compare(a.RemoteIP, b.RemoteIP); c != 0 {
			return c
		}
		if c := cmp.Compare(a.RemotePort, b.RemotePort); c != 0 {
			return c
		}
		return cmp.Compare(a.Inode, b.Inode)
	})
}
