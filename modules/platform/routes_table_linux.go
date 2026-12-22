// modules/platform/routes_table_linux.go
// ListRoutes reads the IPv4 and IPv6 routing tables from /proc/net on Linux.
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

// routeFlagsReject is the RTF_REJECT bit present in both route tables.
const routeFlagsReject = 0x200

// ListRoutes returns the IPv4 and IPv6 routes of the host, IPv4 first, default
// routes first and then ordered by metric. A table that cannot be read is
// skipped while the other one is still returned.
func ListRoutes(ctx context.Context) ([]domain.Route, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list routes: %w", err)
	}
	return listRoutes(ctx, "/proc")
}

// listRoutes reads root/net/route and root/net/ipv6_route. It fails only when
// neither table can be read.
func listRoutes(ctx context.Context, root string) ([]domain.Route, error) {
	var routes []domain.Route
	var firstErr error
	readable := 0
	for _, table := range []struct {
		name  string
		parse func(string) []domain.Route
	}{
		{"route", parseRouteTableV4},
		{"ipv6_route", parseRouteTableV6},
	} {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("list routes: %w", err)
		}
		data, err := os.ReadFile(filepath.Join(root, "net", table.name))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		readable++
		routes = append(routes, table.parse(string(data))...)
	}
	if readable == 0 {
		return nil, fmt.Errorf("list routes: %w", firstErr)
	}
	routes = dedupeRoutes(routes)
	sortRouteTable(routes)
	return routes, nil
}

// parseRouteTableV4 parses /proc/net/route. Malformed lines are skipped.
func parseRouteTableV4(content string) []domain.Route {
	var routes []domain.Route
	for i, line := range strings.Split(content, "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 8 || f[0] == "" {
			continue
		}
		destBytes, ok := decodeIPv4Hex(f[1])
		if !ok {
			continue
		}
		maskBytes, ok := decodeIPv4Hex(f[7])
		if !ok {
			continue
		}
		gatewayBytes, ok := decodeIPv4Hex(f[2])
		if !ok {
			continue
		}
		ones, bits := net.IPMask(maskBytes).Size()
		if bits != 32 {
			continue
		}
		flags, err := strconv.ParseUint(f[3], 16, 32)
		if err != nil {
			continue
		}
		metric, err := strconv.ParseUint(f[6], 10, 32)
		if err != nil {
			continue
		}
		gateway := ""
		if !net.IP(gatewayBytes).Equal(net.IPv4zero) {
			gateway = net.IP(gatewayBytes).String()
		}
		routes = append(routes, domain.Route{
			Family:      "IPv4",
			Destination: net.IP(destBytes).String() + "/" + strconv.Itoa(ones),
			Gateway:     gateway,
			Interface:   f[0],
			Metric:      uint32(metric),
			Reject:      flags&routeFlagsReject != 0,
		})
	}
	return routes
}

// parseRouteTableV6 parses /proc/net/ipv6_route. Malformed lines are skipped.
func parseRouteTableV6(content string) []domain.Route {
	var routes []domain.Route
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 10 || f[9] == "" {
			continue
		}
		dest, ok := parseIPv6Hex(f[0])
		if !ok {
			continue
		}
		prefix, err := strconv.ParseUint(f[1], 16, 8)
		if err != nil || prefix > 128 {
			continue
		}
		gateway, ok := parseIPv6Hex(f[4])
		if !ok {
			continue
		}
		if gateway == "::" {
			gateway = ""
		}
		metric, err := strconv.ParseUint(f[5], 16, 32)
		if err != nil {
			continue
		}
		flags, err := strconv.ParseUint(f[8], 16, 32)
		if err != nil {
			continue
		}
		routes = append(routes, domain.Route{
			Family:      "IPv6",
			Destination: dest + "/" + strconv.Itoa(int(prefix)),
			Gateway:     gateway,
			Interface:   f[9],
			Metric:      uint32(metric),
			Reject:      flags&routeFlagsReject != 0,
		})
	}
	return routes
}

// decodeIPv4Hex decodes the 8-digit little-endian hex address used by
// /proc/net/route into network-order bytes, keeping the zero address.
func decodeIPv4Hex(s string) ([]byte, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != net.IPv4len {
		return nil, false
	}
	return []byte{b[3], b[2], b[1], b[0]}, true
}

// dedupeRoutes drops identical entries, such as the repeated loopback default
// route some kernels list in /proc/net/ipv6_route.
func dedupeRoutes(routes []domain.Route) []domain.Route {
	seen := make(map[domain.Route]bool, len(routes))
	out := routes[:0]
	for _, r := range routes {
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// sortRouteTable orders IPv4 before IPv6, default routes before specific ones,
// then by destination, metric, interface and gateway.
func sortRouteTable(routes []domain.Route) {
	slices.SortStableFunc(routes, func(a, b domain.Route) int {
		if c := cmp.Compare(familyRank(a.Family), familyRank(b.Family)); c != 0 {
			return c
		}
		if c := cmp.Compare(routePrefixBits(a.Destination), routePrefixBits(b.Destination)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Destination, b.Destination); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Metric, b.Metric); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Interface, b.Interface); c != 0 {
			return c
		}
		return cmp.Compare(a.Gateway, b.Gateway)
	})
}

func familyRank(family string) int {
	if family == "IPv4" {
		return 0
	}
	return 1
}

func routePrefixBits(cidr string) int {
	_, prefix, ok := strings.Cut(cidr, "/")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(prefix)
	if err != nil {
		return 0
	}
	return n
}
