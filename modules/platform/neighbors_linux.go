// modules/platform/neighbors_linux.go
// ListNeighbors dumps the ARP and IPv6 neighbor cache from netlink on Linux, with /proc/net/arp fallback.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

//go:build linux

package platform

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// Netlink neighbour dump constants (linux/netlink.h and linux/neighbour.h).
const (
	rtmNewNeigh = 28
	rtmGetNeigh = 30
	nlmsgDone   = 3
	nlmsgError  = 2

	nlmFRequest = 0x1
	nlmFDump    = 0x100 | 0x200

	ndaDst    = 1
	ndaLLAddr = 2
	ndaIfIdx  = 6

	nudIncomplete = 0x01
	nudReachable  = 0x02
	nudStale      = 0x04
	nudDelay      = 0x08
	nudProbe      = 0x10
	nudFailed     = 0x20
	nudNoARP      = 0x40
	nudPermanent  = 0x80
)

// neighborRecvTimeout bounds each netlink receive so context cancellation is
// noticed even while waiting for a dump that never arrives.
const neighborRecvTimeout = 200 * time.Millisecond

// ListNeighbors returns the ARP and IPv6 neighbour entries of the host, IPv4
// first and then ordered by IP address. If the netlink dump fails it falls
// back to /proc/net/arp, which only has IPv4 entries.
func ListNeighbors(ctx context.Context) ([]domain.Neighbor, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list neighbors: %w", err)
	}
	return listNeighbors(ctx, dumpNeighbors, "/proc/net/arp")
}

// listNeighbors separates the dump from the fallback so tests can inject both.
func listNeighbors(ctx context.Context, dump func(context.Context) ([]domain.Neighbor, error),
	procArpPath string) ([]domain.Neighbor, error) {
	neighbors, err := dump(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("list neighbors: %w", ctxErr)
		}
		data, procErr := os.ReadFile(procArpPath)
		if procErr != nil {
			return nil, fmt.Errorf("list neighbors: %w", err)
		}
		neighbors = parseProcNeighbors(string(data))
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list neighbors: %w", err)
	}
	sortNeighbors(neighbors)
	return neighbors, nil
}

// dumpNeighbors requests RTM_GETNEIGH from the kernel over a NETLINK_ROUTE socket.
func dumpNeighbors(ctx context.Context) ([]domain.Neighbor, error) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_ROUTE)
	if err != nil {
		return nil, fmt.Errorf("netlink socket: %w", err)
	}
	defer func() { _ = syscall.Close(fd) }()
	if err := syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return nil, fmt.Errorf("netlink bind: %w", err)
	}
	tv := syscall.NsecToTimeval(int64(neighborRecvTimeout))
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv); err != nil {
		return nil, fmt.Errorf("netlink timeout: %w", err)
	}
	const seq = uint32(1)
	req := make([]byte, 16+12)
	binary.LittleEndian.PutUint32(req[0:4], uint32(len(req)))
	binary.LittleEndian.PutUint16(req[4:6], rtmGetNeigh)
	binary.LittleEndian.PutUint16(req[6:8], nlmFRequest|nlmFDump)
	binary.LittleEndian.PutUint32(req[8:12], seq)
	req[16] = syscall.AF_UNSPEC // ndmsg family: dump every address family
	if err := syscall.Sendto(fd, req, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return nil, fmt.Errorf("netlink send: %w", err)
	}
	names := make(map[int]string)
	resolve := func(index int) string {
		if name, ok := names[index]; ok {
			return name
		}
		name := ""
		if iface, err := net.InterfaceByIndex(index); err == nil {
			name = iface.Name
		}
		names[index] = name
		return name
	}
	buf := make([]byte, 32*1024)
	var out []domain.Neighbor
	for {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("netlink dump: %w", err)
		}
		n, _, err := syscall.Recvfrom(fd, buf, 0)
		if err != nil {
			if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
				continue
			}
			return nil, fmt.Errorf("netlink receive: %w", err)
		}
		entries, done, err := parseNetlinkNeighbors(buf[:n], seq, resolve)
		if err != nil {
			return nil, err
		}
		out = append(out, entries...)
		if done {
			return out, nil
		}
	}
}

// parseNetlinkNeighbors decodes a buffer of netlink messages, returning the
// neighbours found and whether NLMSG_DONE was seen.
func parseNetlinkNeighbors(data []byte, seq uint32,
	resolve func(int) string) ([]domain.Neighbor, bool, error) {
	if len(data) > 0 && len(data) < 16 {
		return nil, false, fmt.Errorf("netlink message: short header")
	}
	var out []domain.Neighbor
	for off := 0; off+16 <= len(data); {
		length := int(binary.LittleEndian.Uint32(data[off : off+4]))
		if length < 16 || off+length > len(data) {
			return nil, false, fmt.Errorf("netlink message: invalid length %d", length)
		}
		msgType := binary.LittleEndian.Uint16(data[off+4 : off+6])
		msgSeq := binary.LittleEndian.Uint32(data[off+8 : off+12])
		body := data[off+16 : off+length]
		if msgSeq == seq {
			switch msgType {
			case nlmsgDone:
				return out, true, nil
			case nlmsgError:
				if len(body) < 4 {
					return nil, false, fmt.Errorf("netlink error: short message")
				}
				code := int32(binary.LittleEndian.Uint32(body[0:4]))
				if code != 0 {
					return nil, false, fmt.Errorf("netlink error: %w", syscall.Errno(-code))
				}
			case rtmNewNeigh:
				if n, ok := parseNeighborMessage(body, resolve); ok {
					out = append(out, n)
				}
			}
		}
		off += (length + 3) &^ 3
	}
	return out, false, nil
}

// parseNeighborMessage parses one ndmsg and its rtattr list.
func parseNeighborMessage(body []byte, resolve func(int) string) (domain.Neighbor, bool) {
	if len(body) < 12 {
		return domain.Neighbor{}, false
	}
	family := body[0]
	if family != syscall.AF_INET && family != syscall.AF_INET6 {
		return domain.Neighbor{}, false
	}
	ifindex := int(int32(binary.LittleEndian.Uint32(body[4:8])))
	state := binary.LittleEndian.Uint16(body[8:10])
	stateName := neighborState(state)
	if stateName == "NOARP" {
		// NOARP-only entries are loopback and multicast mappings, not real neighbours.
		return domain.Neighbor{}, false
	}
	var dst, macRaw []byte
	for off := 12; off+4 <= len(body); {
		rtaLen := int(binary.LittleEndian.Uint16(body[off : off+2]))
		rtaType := binary.LittleEndian.Uint16(body[off+2 : off+4])
		if rtaLen < 4 || off+rtaLen > len(body) {
			break
		}
		payload := body[off+4 : off+rtaLen]
		switch rtaType {
		case ndaDst:
			dst = payload
		case ndaLLAddr:
			macRaw = payload
		case ndaIfIdx:
			if len(payload) >= 4 {
				ifindex = int(binary.LittleEndian.Uint32(payload[0:4]))
			}
		}
		off += (rtaLen + 3) &^ 3
	}
	ip, familyName, ok := neighborIP(family, dst)
	if !ok {
		return domain.Neighbor{}, false
	}
	mac := ""
	if len(macRaw) == 6 {
		if normalized, ok := normalizeMAC(net.HardwareAddr(macRaw).String()); ok {
			mac = normalized
		}
	}
	iface := ""
	if resolve != nil {
		iface = resolve(ifindex)
	}
	return domain.Neighbor{
		Family:    familyName,
		IP:        ip,
		MAC:       mac,
		Interface: iface,
		State:     stateName,
	}, true
}

// neighborIP converts the NDA_DST payload into an address string.
func neighborIP(family byte, dst []byte) (string, string, bool) {
	switch {
	case family == syscall.AF_INET && len(dst) == net.IPv4len:
		return net.IP(dst).String(), "IPv4", true
	case family == syscall.AF_INET6 && len(dst) == net.IPv6len:
		return net.IP(dst).String(), "IPv6", true
	default:
		return "", "", false
	}
}

// neighborState translates the NUD_* bitmask into one display state.
func neighborState(state uint16) string {
	switch {
	case state&nudPermanent != 0:
		return "PERMANENT"
	case state&nudReachable != 0:
		return "REACHABLE"
	case state&nudDelay != 0:
		return "DELAY"
	case state&nudProbe != 0:
		return "PROBE"
	case state&nudStale != 0:
		return "STALE"
	case state&nudIncomplete != 0:
		return "INCOMPLETE"
	case state&nudFailed != 0:
		return "FAILED"
	case state&nudNoARP != 0:
		return "NOARP"
	default:
		return "NONE"
	}
}

// parseProcNeighbors parses /proc/net/arp as a fallback. Complete entries are
// REACHABLE; entries without the complete flag are INCOMPLETE.
func parseProcNeighbors(content string) []domain.Neighbor {
	var out []domain.Neighbor
	for i, line := range strings.Split(content, "\n") {
		if i == 0 {
			continue // header
		}
		f := strings.Fields(line)
		if len(f) < 6 || f[0] == "" {
			continue
		}
		flags, err := strconv.ParseUint(f[2], 0, 32)
		if err != nil {
			continue
		}
		state := "INCOMPLETE"
		if flags&0x2 != 0 {
			state = "REACHABLE"
		}
		mac := ""
		if normalized, ok := normalizeMAC(f[3]); ok && normalized != "00:00:00:00:00:00" {
			mac = normalized
		}
		out = append(out, domain.Neighbor{
			Family: "IPv4", IP: f[0], MAC: mac, Interface: f[5], State: state,
		})
	}
	return out
}

// sortNeighbors orders IPv4 before IPv6 and then by numeric IP and interface.
func sortNeighbors(neighbors []domain.Neighbor) {
	slices.SortStableFunc(neighbors, func(a, b domain.Neighbor) int {
		if a.Family != b.Family {
			if a.Family == "IPv4" {
				return -1
			}
			return 1
		}
		aa, aerr := netip.ParseAddr(a.IP)
		bb, berr := netip.ParseAddr(b.IP)
		if aerr == nil && berr == nil {
			if c := aa.Compare(bb); c != 0 {
				return c
			}
		} else if c := cmp.Compare(a.IP, b.IP); c != 0 {
			return c
		}
		return cmp.Compare(a.Interface, b.Interface)
	})
}
